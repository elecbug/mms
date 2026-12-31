package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/game"
	"github.com/gorilla/websocket"
)

func dial(t *testing.T, s *httptest.Server, cookie *http.Cookie, origin, query string, status int) *websocket.Conn {
	t.Helper()
	h := http.Header{"Origin": []string{origin}}
	if cookie != nil {
		h.Set("Cookie", cookie.String())
	}
	dialer := *websocket.DefaultDialer
	if strings.HasPrefix(s.URL, "https:") {
		dialer.TLSClientConfig = s.Client().Transport.(*http.Transport).TLSClientConfig
	}
	c, res, err := dialer.Dial("ws"+strings.TrimPrefix(s.URL, "http")+"/ws"+query, h)
	if res == nil || res.StatusCode != status {
		t.Fatalf("WebSocket: %v %v", res, err)
	}
	if status == 101 {
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		_ = c.SetReadDeadline(time.Now().Add(7 * time.Second))
	} else {
		res.Body.Close()
	}
	return c
}

func TestTLSProxyLoginAndSocket(t *testing.T) {
	// Cloud Run terminates TLS before forwarding HTTP and WebSocket upgrades
	// to the container. Verify the complete path with a trusted test certificate.
	s, backend := testServer(t, game.DefaultConfig())
	s.options.SecureCookies, s.options.CloudRun = true, true
	upstream, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	edge := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(upstream))
	t.Cleanup(edge.Close)
	_, c := signup(t, edge, "TLSPlayer", "temporary-test", nil)
	if c == nil || c.Name != "__Host-mms_session" || !c.Secure || !c.HttpOnly {
		t.Fatal("invalid HTTPS session")
	}
	request(t, edge, "/api/profile", "", c, 200)
	dial(t, edge, c, strings.Replace(edge.URL, "https:", "http:", 1), "", 403)
	conn, _ := join(t, edge, c, "practice", "")
	snapshot := message(t, conn, "state").State
	if len(snapshot.Players) != 1 || snapshot.Players[0].Name != "TLSPlayer" || snapshot.Players[0].Guest {
		t.Fatal("secure WebSocket did not use the signed-in player")
	}
	request(t, edge, "/api/auth/logout", "{}", c, 200)
	if msg := message(t, conn, "error"); msg.Code != "session" {
		t.Fatalf("expected socket revocation, got %v", msg)
	}
}

func message(t *testing.T, c *websocket.Conn, kind string) outgoing {
	t.Helper()
	var msg outgoing
	if err := c.ReadJSON(&msg); err != nil {
		t.Fatalf("reading %s: %v", kind, err)
	}
	if msg.Type != kind {
		t.Fatalf("got %+v, want %s", msg, kind)
	}
	return msg
}

func send(t *testing.T, c *websocket.Conn, body string) {
	t.Helper()
	if err := c.WriteMessage(websocket.TextMessage, []byte(body)); err != nil {
		t.Fatal(err)
	}
}

func join(t *testing.T, s *httptest.Server, cookie *http.Cookie, mode, room string) (*websocket.Conn, outgoing) {
	t.Helper()
	c := dial(t, s, cookie, s.URL, "", 101)
	if err := c.WriteJSON(game.JoinRequest{Type: "join", Mode: mode, Room: room, GameMode: game.Hardcore}); err != nil {
		t.Fatal(err)
	}
	return c, message(t, c, "welcome")
}

func TestSocketHandshakeAndPlay(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, alice := signup(t, server, "Alice", "temporary-alice", nil)
	_, bob := signup(t, server, "Bob", "temporary-bob", nil)
	dial(t, server, nil, server.URL, "", 401)
	dial(t, server, alice, "https://other.example", "", 403)
	dial(t, server, alice, server.URL, "?token=bad", 400)
	bad := dial(t, server, alice, server.URL, "", 101)
	send(t, bad, `{"type":"ready"}`)
	if message(t, bad, "error").Code != "room" {
		t.Fatal("bad handshake accepted")
	}

	a, welcome := join(t, server, alice, "create", "")
	if welcome.PlayerID != "p1" || len(welcome.RoomID) != 6 {
		t.Fatal("missing room code")
	}
	message(t, a, "state")
	b, _ := join(t, server, bob, "join", welcome.RoomID)
	if s := message(t, a, "state").State; len(s.Players) != 2 || s.Phase != "waiting" {
		t.Fatal("peer did not join")
	}
	message(t, b, "state")
	send(t, a, `{"type":"ready"}`)
	message(t, a, "state")
	message(t, b, "state")
	send(t, b, `{"type":"ready"}`)
	for _, c := range []*websocket.Conn{a, b} {
		state := message(t, c, "state").State
		if state.Phase != game.PhaseWaiting || state.CountdownMsLeft <= 0 || state.CountdownMsLeft > 3000 ||
			state.Round != 0 || len(state.Revealed) != 0 {
			t.Fatalf("wrong countdown state: %+v", state)
		}
	}
	message(t, b, "state")
	s := message(t, a, "state").State
	if s.Phase != "playing" || s.CountdownMsLeft != 0 || len(s.Revealed) < 9 {
		t.Fatal("wrong initial state")
	}
	send(t, a, `{"type":"reveal","round":1}`)
	message(t, a, "error")
	open := map[int]bool{}
	for _, c := range s.Revealed {
		open[c.X+c.Y*s.Width] = true
	}
	i := 0
	for open[i] {
		i++
	}
	x, y := i%s.Width, i/s.Width
	if err := a.WriteJSON(game.Action{Type: "mark", Round: 1, X: &x, Y: &y, State: game.MarkFlag}); err != nil {
		t.Fatal(err)
	}
	if len(message(t, a, "state").State.Marks) != 1 || len(message(t, b, "state").State.Marks) != 0 {
		t.Fatal("mark not private")
	}
	a.Close()
	if message(t, b, "state").State.Players[0].Connected {
		t.Fatal("missing disconnect")
	}
	again, back := join(t, server, alice, "resume", welcome.RoomID)
	if back.PlayerID != welcome.PlayerID || len(message(t, again, "state").State.Marks) != 1 {
		t.Fatal("failed to resume")
	}
	message(t, b, "state")
	send(t, b, `{"type":"resign","round":1}`)
	message(t, b, "state")
	result := message(t, again, "state").State.Result
	if result == nil || result.WinnerID != "p1" || result.Reason != "resign" {
		t.Fatal("wrong resignation outcome")
	}
	send(t, b, `{"type":"returnWaiting","roomId":"`+welcome.RoomID+`","phase":"ended","round":1}`)
	var waiting *game.Snapshot
	for _, c := range []*websocket.Conn{again, b} {
		waiting = message(t, c, "state").State
		if waiting.Phase != game.PhaseWaiting || waiting.ReturnedBy != "p2" || waiting.HostID != "p1" ||
			waiting.Result != nil || len(waiting.Revealed) != 0 || len(waiting.Marks) != 0 || waiting.Chat == nil {
			t.Fatalf("incomplete waiting state: %+v", waiting)
		}
	}
	settings := game.Settings{GameMode: game.Normal, Capacity: 3, Level: "easy"}
	if err := again.WriteJSON(game.Action{Type: "settings", RoomID: waiting.RoomID, Phase: waiting.Phase, Round: waiting.Round,
		Roster: waiting.Roster, SettingsVersion: waiting.SettingsVersion, Settings: &settings}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*websocket.Conn{again, b} {
		if state := message(t, c, "state").State; state.Settings != settings || state.SettingsVersion <= waiting.SettingsVersion {
			t.Fatalf("room settings did not reach both players: %+v", state)
		}
	}
	send(t, b, `{"type":"leave"}`)
	message(t, b, "left")
	message(t, again, "state")
	request(t, server, "/api/auth/logout", "{}", alice, 200)
	if msg := message(t, again, "error"); msg.Code != "session" {
		t.Fatalf("revocation: %+v", msg)
	}
}

func TestPrivateMatchesRequireSignIn(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, member := signup(t, server, "Host", "temporary-host", nil)
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	host, private := join(t, server, member, "create", "")
	message(t, host, "state")
	for _, req := range []game.JoinRequest{
		{Type: "join", Mode: "create"},
		{Type: "join", Mode: "join", Room: private.RoomID},
		{Type: "join", Mode: "join", Room: "000000"},
	} {
		conn := dial(t, server, guest, server.URL, "", 101)
		if err := conn.WriteJSON(req); err != nil {
			t.Fatal(err)
		}
		if msg := message(t, conn, "error"); msg.Code != "room" || msg.Error != game.ErrPrivateSignIn.Error() {
			t.Fatalf("guest %s: %+v", req.Mode, msg)
		}
	}
	// Refusing a private invitation does not revoke the guest session.
	public, w := join(t, server, guest, "quick", "")
	if s := message(t, public, "state").State; w.RoomID == private.RoomID || s.Mode != "quick" || !s.Players[0].Guest {
		t.Fatal("guest did not reach a separate public match")
	}
}

func TestEmptyRoomSearch(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, guest := request(t, server, "/api/auth/guest", `{"name":"Searcher"}`, nil, 200)
	first := dial(t, server, guest, server.URL, "", 101)
	send(t, first, `{"type":"join","mode":"any"}`)
	if msg := message(t, first, "error"); msg.Code != "room" || msg.Reason != "no_open_room" {
		t.Fatalf("empty search from lobby: %+v", msg)
	}

	c, _ := join(t, server, guest, "quick", "")
	message(t, c, "state")
	send(t, c, `{"type":"any"}`)
	if msg := message(t, c, "error"); msg.Code != "rule" || msg.Reason != "no_open_room" {
		t.Fatalf("empty search from waiting room: %+v", msg)
	}
	send(t, c, `{"type":"ready"}`)
	if !message(t, c, "state").State.Players[0].Ready {
		t.Fatal("could not ready up in the same room after an empty search")
	}
}

func TestDeadlineAndShutdown(t *testing.T) {
	cfg := game.DefaultConfig()
	cfg.IdleAfter = time.Second
	cfg.DisconnectGrace = 1500 * time.Millisecond
	s, server := testServer(t, cfg)
	_, alice := request(t, server, "/api/auth/guest", "{}", nil, 200)
	_, bob := request(t, server, "/api/auth/guest", "{}", nil, 200)
	a, _ := join(t, server, alice, "quick", "")
	message(t, a, "state")
	b, _ := join(t, server, bob, "quick", "")
	message(t, b, "state")
	message(t, a, "state")
	send(t, a, `{"type":"ready"}`)
	message(t, a, "state")
	send(t, b, `{"type":"ready"}`)
	if state := message(t, a, "state").State; state.CountdownMsLeft <= 0 || state.IdleMsLeft != 0 {
		t.Fatal("hardcore clock started before the match")
	}
	initial := message(t, a, "state").State.RevealedSafe
	b.Close()
	var last game.Snapshot
	for last.Phase != "ended" {
		last = *message(t, a, "state").State
	}
	if last.RevealedSafe != initial+1 || last.Result.Reason != "disconnect" || last.Result.WinnerID != "p1" {
		t.Fatalf("deadline outcome: %+v", last)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.ReadMessage(); err == nil {
		t.Fatal("socket left open by shutdown")
	}
}

func TestSocketChat(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, alice := request(t, server, "/api/auth/guest", `{"name":"Alice"}`, nil, 200)
	_, bob := request(t, server, "/api/auth/guest", `{"name":"Bob"}`, nil, 200)
	a, w := join(t, server, alice, "quick", "")
	initial := message(t, a, "state").State
	if initial.Chat == nil || len(initial.Chat) != 0 {
		t.Fatal("first frame should reset any old room transcript")
	}
	send(t, a, `{"type":"chat","roomId":"wrong","text":"stale"}`)
	if msg := message(t, a, "error"); msg.Code != "rule" {
		t.Fatal("unexpected error for stale room")
	}
	send(t, a, `{"type":"chat","roomId":"`+w.RoomID+`","playerId":"p2","name":"Bob","text":" <hey> "}`)
	greeting := message(t, a, "state").State
	want := game.ChatMessage{ID: greeting.Seq, PlayerID: w.PlayerID, Name: initial.Players[0].Name, Text: "<hey>"}
	if len(greeting.Chat) != 1 || greeting.Chat[0].SentAt <= 0 {
		t.Fatal("missing server timestamp")
	}
	want.SentAt = greeting.Chat[0].SentAt
	if greeting.Chat[0] != want {
		t.Fatalf("forged sender or altered text: %+v", greeting.Chat)
	}
	joinBob := func(mode, room string) *websocket.Conn {
		t.Helper()
		c := dial(t, server, bob, server.URL, "", 101)
		send(t, c, `{"type":"join","mode":"`+mode+`","room":"`+room+`","gameMode":"hardcore","chatDeltas":true}`)
		message(t, c, "welcome")
		return c
	}
	b := joinBob("quick", "")
	if s := message(t, b, "state").State; s.Chat == nil || len(s.Chat) != 0 {
		t.Fatal("new participant saw chat before joining")
	}
	if s := message(t, a, "state").State; s.Chat != nil {
		t.Fatal("resent unchanged chat on player join")
	}
	send(t, a, `{"type":"chat","roomId":"`+w.RoomID+`","text":"welcome"}`)
	if s := message(t, b, "state").State; s.KeepChat != 0 || len(s.Chat) != 1 || s.Chat[0].Text != "welcome" {
		t.Fatal("participant did not see new chat")
	} else {
		want = s.Chat[0]
	}
	message(t, a, "state")
	send(t, a, `{"type":"chat","roomId":"`+w.RoomID+`","text":"ready?"}`)
	if s := message(t, a, "state").State; s.KeepChat != 0 || len(s.Chat) != 3 {
		t.Fatal("legacy client lost the full conversation")
	}
	update := message(t, b, "state").State
	if update.KeepChat != 1 || len(update.Chat) != 1 || update.Chat[0].Text != "ready?" {
		t.Fatal("expected only the new line after the visible greeting")
	}
	b.Close()
	message(t, a, "state")
	b = joinBob("resume", w.RoomID)
	if s := message(t, b, "state").State; s.KeepChat != 0 || !slices.Equal(s.Chat, []game.ChatMessage{want, update.Chat[0]}) {
		t.Fatal("resume did not restore exactly the two visible lines")
	}
	message(t, a, "state")
	send(t, a, `{"type":"leave"}`)
	message(t, a, "left")
	if s := message(t, b, "state").State; s.Chat == nil || len(s.Chat) != 0 {
		t.Fatal("waiting room did not clear a departed player's messages")
	}
}

func TestVisibleChatUpdates(t *testing.T) {
	var current, legacy chatCursor
	var shown []game.ChatMessage
	var before, after int
	s := game.Snapshot{RoomID: "ABC123", Mode: "quick", Phase: game.PhaseWaiting, Roster: 2}
	check := func(want []game.ChatMessage, keep int) {
		t.Helper()
		s.Seq++
		s.Chat = slices.Clone(want)
		full, delta := s, s
		legacy.reduce(&full, false)
		current.reduce(&delta, true)
		if full.KeepChat != 0 || delta.KeepChat != keep || keep > len(shown) {
			t.Fatal("unexpected number of reused rows", delta.KeepChat, keep)
		}
		if (full.Chat == nil) != (delta.Chat == nil) || full.Chat != nil && !slices.Equal(full.Chat, want) {
			t.Fatal("changed legacy chat or inconsistent omission")
		}
		if delta.Chat != nil {
			shown = append(slices.Clone(shown[len(shown)-keep:]), delta.Chat...)
		}
		if !slices.Equal(shown, want) {
			t.Fatal("reconstructed chat differs from the viewer's filtered list", s.Seq)
		}
		size := func(snapshot game.Snapshot) int {
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			return len(data)
		}
		before += size(full)
		after += size(delta)
	}
	check(nil, 0)
	var rows []game.ChatMessage
	for i := range 50 {
		rows = append(rows, game.ChatMessage{ID: uint64(3*i + 1), SentAt: 1800000000000 + int64(i)*2000,
			PlayerID: "p1", Name: "Alice", Text: "같이 한 칸씩 열어 볼까요?"})
		if len(rows) > 30 {
			rows = rows[1:]
		}
		check(rows, len(rows)-1)
	}
	t.Logf("50 chat updates and initial snapshot, legacy %d bytes, negotiated %d bytes", before, after)
	if after*2 >= before {
		t.Fatal("expected fewer than half the encoded bytes")
	}
	check(rows, 0) // Unchanged.
	check(rows[1:29], 0)
	check(rows[5:30], 24)                                   // Expiry and append were coalesced.
	check(append(slices.Clone(rows[5:9]), rows[10:]...), 0) // Block a sender in the middle.
	check(rows[5:], 0)                                      // Unblock.
	check(nil, 0)
	check(rows[:2], 0)
	s.Roster++
	check(rows[:3], 0)
	s.Phase, s.Round = game.PhasePlaying, 1
	check(rows[:4], 0)
	check(rows[:5], 4)
	s.Phase = game.PhaseEnded
	check(rows[:6], 0)
	check(rows[:7], 6)
	s.Phase, s.ReturnedBy = game.PhaseWaiting, "p1"
	check(rows[:8], 0)
	s.RoomID = "DEF456"
	check(rows[:9], 0)
}

func TestSmallBoardDeltas(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	for _, options := range []streamOptions{{}, {BoardDeltas: true}, {EventDeltas: true}, {PlayerDeltas: true},
		{BoardDeltas: true, EventDeltas: true, PlayerDeltas: true}} {
		optIn := options.BoardDeltas
		c := dial(t, server, guest, server.URL, "", 101)
		hello := map[string]any{"type": "join", "mode": "practice"}
		if optIn {
			hello["boardDeltas"] = true
		}
		if options.EventDeltas {
			hello["eventDeltas"] = true
		}
		if options.PlayerDeltas {
			hello["playerDeltas"] = true
		}
		if err := c.WriteJSON(hello); err != nil {
			t.Fatal(err)
		}
		welcome := message(t, c, "welcome")
		s := message(t, c, "state").State
		if s.Delta || len(s.Revealed) < 9 || s.Width*s.Height >= 1024 || s.KeepEvents != 0 || len(s.Events) != 1 || s.PartialPlayers || len(s.Players) != 1 {
			t.Fatal("expected initial full small board")
		}
		covered := make([]bool, s.Width*s.Height)
		for _, cell := range s.Revealed {
			covered[cell.X+cell.Y*s.Width] = true
		}
		i := 0
		for covered[i] {
			i++
		}
		x, y := i%s.Width, i/s.Width
		for _, state := range []string{game.MarkFlag, game.MarkQuestion, ""} {
			if err := c.WriteJSON(game.Action{Type: "mark", Round: s.Round, X: &x, Y: &y, State: state}); err != nil {
				t.Fatal(err)
			}
			u := message(t, c, "state").State
			if u.Delta != optIn || u.RevealedSafe != s.RevealedSafe || optIn && len(u.Revealed) != 0 || !optIn && len(u.Revealed) != len(s.Revealed) {
				t.Fatalf("wrong board update for opt-in %t", optIn)
			}
			if options.EventDeltas {
				if u.KeepEvents != len(s.Events) || u.Events == nil || len(u.Events) != 0 {
					t.Fatal("expected an empty event append and retained start")
				}
			} else if u.KeepEvents != 0 || !slices.Equal(u.Events, s.Events) {
				t.Fatal("omitted events without negotiation")
			}
			if options.PlayerDeltas {
				if !u.PartialPlayers || u.Players == nil || len(u.Players) > 0 {
					t.Fatal("expected unchanged player on a mark")
				}
			} else if u.PartialPlayers || !slices.Equal(u.Players, s.Players) {
				t.Fatal("omitted players without negotiation")
			}
			if !optIn && state == "" {
				if len(u.Marks) != 0 {
					t.Fatal("full board kept a removed mark")
				}
			} else if len(u.Marks) != 1 || u.Marks[0] != (game.PublicMark{X: x, Y: y, State: state}) {
				t.Fatal("lost mark update")
			}
		}
		if optIn {
			replacement := dial(t, server, guest, server.URL, "", 101)
			hello["mode"], hello["room"] = "resume", welcome.RoomID
			if err := replacement.WriteJSON(hello); err != nil {
				t.Fatal(err)
			}
			message(t, replacement, "welcome")
			if restored := message(t, replacement, "state").State; restored.Delta || len(restored.Revealed) != len(s.Revealed) || restored.KeepEvents != 0 || len(restored.Events) == 0 || restored.PartialPlayers || len(restored.Players) != 1 {
				t.Fatal("new socket reused an old board baseline")
			}
			c = replacement
		}
		send(t, c, `{"type":"leave"}`)
		message(t, c, "left")
	}
}

func TestHeartbeatDelay(t *testing.T) {
	now := time.Now()
	lease := time.Minute
	for _, tc := range []struct {
		age, want time.Duration
	}{
		{-time.Millisecond, time.Millisecond}, {0, 30 * time.Second},
		{10 * time.Second, 20 * time.Second}, {20 * time.Second, 10 * time.Second},
		{30 * time.Second, time.Millisecond}, {60 * time.Second, time.Millisecond},
	} {
		if got := heartbeatDelay(now, now.Add(-tc.age), time.Time{}, lease); got != tc.want {
			t.Errorf("age %v, delay %v, want %v", tc.age, got, tc.want)
		}
	}
	if heartbeatDelay(now, time.Time{}, time.Time{}, lease) != time.Millisecond {
		t.Fatal("missing committed state delayed a heartbeat")
	}
	if heartbeatDelay(now, now.Add(-4*time.Minute), time.Time{}, game.SoloResultLease) != time.Minute {
		t.Fatal("solo results should renew at five minutes")
	}
	last := now.Add(-2 * time.Second)
	if heartbeatDelay(now, now.Add(-35*time.Second), last, lease) != 28*time.Second ||
		heartbeatDelay(now, now.Add(-time.Second), last, lease) != 29*time.Second {
		t.Fatal("an older observation overrode the most recent committed renewal")
	}
}

func TestVisibleEventUpdates(t *testing.T) {
	var cursor eventCursor
	var shown []game.Event
	before, after := 0, 0
	check := func(state game.Snapshot, wantFull bool) {
		t.Helper()
		wanted := slices.Clone(state.Events)
		size := func() int {
			data, err := json.Marshal(outgoing{Type: "state", State: &state})
			if err != nil {
				t.Fatal(err)
			}
			return len(data)
		}
		before += size()
		cursor.reduce(&state)
		after += size()
		if state.KeepEvents > len(shown) || wantFull && state.KeepEvents != 0 {
			t.Fatal("invalid previous event count", state.KeepEvents)
		}
		shown = append(slices.Clone(shown[len(shown)-state.KeepEvents:]), state.Events...)
		if !slices.Equal(shown, wanted) {
			t.Fatalf("event mismatch at sequence %d", state.Seq)
		}
	}
	frame := game.Snapshot{RoomID: "ABC123", Round: 1, Phase: game.PhasePlaying, Width: 12, Height: 12, Mode: "quick",
		Players: []game.Player{{ID: "p1", Name: "Alice", Connected: true}, {ID: "p2", Name: "Bob", Connected: true}},
		Marks:   []game.PublicMark{}, Revealed: []game.PublicCell{}}
	for i := range 101 {
		frame.Seq = uint64(i + 1)
		e := game.Event{AtUnixMs: 1800000000000 + int64(i)*400, PlayerID: "p1", Type: "reveal", Message: "Alice · 1칸  +10.0", Tiles: 1, Points: 10}
		frame.Events = append(frame.Events, e)
		if len(frame.Events) > 12 {
			frame.Events = frame.Events[1:]
		}
		check(frame, i == 0)
	}
	t.Logf("101 two-player event frames: %d -> %d JSON bytes", before, after)
	if after >= before/2 {
		t.Fatal("repeated event tail still dominates frames")
	}
	// Simulate coalesced turns with a private hit filtered out and no
	// publicly visible event appended. The old prefix must still drop.
	frame.Events = frame.Events[3:]
	check(frame, false)
	frame.Round++
	check(frame, true)
	frame.RoomID = "XYZ789"
	check(frame, true)
	frame.Phase = game.PhaseEnded
	check(frame, true)
	frame.Phase = game.PhasePlaying
	check(frame, true)
	frame.Events = []game.Event{}
	check(frame, true)
}

func TestVisiblePlayerUpdates(t *testing.T) {
	var cursor playerCursor
	room := game.Snapshot{RoomID: "ABCDEF", Phase: game.PhasePlaying, Round: 1, Roster: 4, Seq: 1,
		Players: []game.Player{{ID: "p1", Name: "Alpha"}, {ID: "p2", Name: "Beta"}, {ID: "p3", Name: "Gamma"}, {ID: "p4", Name: "Delta"}},
		Mode:    "quick", Width: 16, Height: 16, MineCount: 45, SafeTotal: 211,
		Revealed: []game.PublicCell{}, Marks: []game.PublicMark{}, Events: []game.Event{}}
	for i := range room.Players {
		room.Players[i].Connected = true
	}
	room.Capacity, room.Level, room.GameMode = 4, "hard", "normal"
	var shown []game.Player
	var before, after int
	size := func(frame *game.Snapshot) int {
		data, err := json.Marshal(outgoing{Type: "state", State: frame})
		if err != nil {
			t.Fatal(err)
		}
		return len(data)
	}
	check := func(changed int) {
		t.Helper()
		frame := room
		frame.Players = slices.Clone(room.Players)
		for i, p := range frame.Players {
			if p.LastOpen != nil {
				open := *p.LastOpen
				frame.Players[i].LastOpen = &open
			}
		}
		before += size(&frame)
		cursor.reduce(&frame)
		after += size(&frame)
		if frame.PartialPlayers != (changed >= 0) || frame.Players == nil || changed >= 0 && len(frame.Players) != changed {
			t.Fatalf("unexpected player update at seq=%d, partial=%v, count=%d, want=%d", frame.Seq, frame.PartialPlayers, len(frame.Players), changed)
		}
		if frame.PartialPlayers {
			for _, p := range frame.Players {
				for i, prev := range shown {
					if prev.ID == p.ID {
						shown[i] = p
					}
				}
			}
		} else {
			shown = slices.Clone(frame.Players)
		}
		if !reflect.DeepEqual(room.Players, shown) {
			t.Fatal("lost a player change")
		}
	}
	check(-1)
	room.Delta = true
	for i := range 100 {
		room.Seq++
		p := &room.Players[i%4]
		p.Score += 11
		p.SafeClicks++
		p.OpenedSafe++
		p.LastOpen = &game.SafeOpen{Seq: room.Seq, Index: i}
		room.Revealed = []game.PublicCell{{X: i % 16, Y: i / 16, Value: 2, OpenedBy: p.ID}}
		room.RevealedSafe++
		check(1)
	}
	t.Logf("101 four-player frames: %d -> %d JSON bytes", before, after)
	if after*3 >= before*2 {
		t.Fatal("unchanged players still dominate frames")
	}
	check(0)
	room.Players[1].GraceMsLeft = 3000
	room.Players[2].MineHits = 1
	check(2)
	room.Players[1].GraceMsLeft = 0
	room.Players[2].LastOpen = nil
	room.Players[3].Avatar.Hat = "blue"
	check(3)
	room.Players[0].LastOpen.Seq++
	check(1)
	room.Players[0], room.Players[2] = room.Players[2], room.Players[0]
	check(-1)
	room.Players = room.Players[:3]
	check(-1)
	room.Roster++
	check(-1)
	room.Round++
	check(-1)
	room.RoomID = "GHIJKL"
	check(-1)
	room.Phase = game.PhaseEnded
	check(-1)
	room.Phase = game.PhaseWaiting
	check(-1)
	room.Phase = game.PhasePlaying
	check(-1)
}
