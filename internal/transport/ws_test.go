package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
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

func TestBoardCursor(t *testing.T) {
	first := func() game.Snapshot {
		return game.Snapshot{Width: 100, Height: 100, Phase: game.PhasePlaying, Round: 1,
			Revealed: []game.PublicCell{{X: 50, Y: 50, OpenedBy: "start"}},
			Marks:    []game.PublicMark{{X: 2, Y: 3, State: game.MarkQuestion}}}
	}
	var cursor boardCursor
	s := first()
	cursor.reduce(&s, false)
	if s.Delta || len(s.Revealed) != 1 || len(s.Marks) != 1 {
		t.Fatal("first frame was incomplete")
	}
	s = first()
	s.Revealed = append(s.Revealed, game.PublicCell{X: 2, Y: 3, Value: -1, OpenedBy: "p1"})
	s.Marks = []game.PublicMark{{X: 1, Y: 1, State: game.MarkFlag}}
	cursor.reduce(&s, false)
	if !s.Delta || len(s.Revealed) != 1 || s.Revealed[0].Value != -1 || len(s.Marks) != 2 || s.Marks[1].State != "" {
		t.Fatalf("lost hit or mark removal: %+v", s)
	}
	s = first()
	s.Round = 2
	cursor.reduce(&s, false)
	if s.Delta || len(s.Revealed) != 1 {
		t.Fatal("rematch retained prior cursor")
	}
	s = first()
	s.Phase = game.PhaseEnded
	cursor.reduce(&s, false)
	if s.Delta || len(s.Revealed) != 1 {
		t.Fatal("ended game needs full board")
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
	b, _ := join(t, server, bob, "quick", "")
	if s := message(t, b, "state").State; s.Chat == nil || len(s.Chat) != 0 {
		t.Fatal("new participant saw chat before joining")
	}
	if s := message(t, a, "state").State; s.Chat != nil {
		t.Fatal("resent unchanged chat on player join")
	}
	send(t, a, `{"type":"chat","roomId":"`+w.RoomID+`","text":"welcome"}`)
	if s := message(t, b, "state").State; len(s.Chat) != 1 || s.Chat[0].Text != "welcome" {
		t.Fatal("participant did not see new chat")
	} else {
		want = s.Chat[0]
	}
	message(t, a, "state")
	b.Close()
	message(t, a, "state")
	b, _ = join(t, server, bob, "resume", w.RoomID)
	if s := message(t, b, "state").State; len(s.Chat) != 1 || s.Chat[0] != want {
		t.Fatal("resume did not replay chat")
	}
	message(t, a, "state")
	send(t, a, `{"type":"leave"}`)
	message(t, a, "left")
	if s := message(t, b, "state").State; s.Chat == nil || len(s.Chat) != 0 {
		t.Fatal("waiting room did not clear a departed player's messages")
	}
}

func TestSmallBoardDeltas(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	for _, optIn := range []bool{false, true} {
		c := dial(t, server, guest, server.URL, "", 101)
		hello := map[string]any{"type": "join", "mode": "practice"}
		if optIn {
			hello["boardDeltas"] = true
		}
		if err := c.WriteJSON(hello); err != nil {
			t.Fatal(err)
		}
		welcome := message(t, c, "welcome")
		s := message(t, c, "state").State
		if s.Delta || len(s.Revealed) < 9 || s.Width*s.Height >= 1024 {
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
			if restored := message(t, replacement, "state").State; restored.Delta || len(restored.Revealed) != len(s.Revealed) {
				t.Fatal("new socket reused an old board baseline")
			}
			c = replacement
		}
		send(t, c, `{"type":"leave"}`)
		message(t, c, "left")
	}
}

func TestHeartbeatDue(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		age  time.Duration
		want bool
	}{
		{-time.Millisecond, true}, {0, false}, {10*time.Second - time.Millisecond, false},
		{10 * time.Second, true}, {20 * time.Second, true}, {30 * time.Second, true},
	} {
		if heartbeatDue(now, now.Add(-tc.age)) != tc.want {
			t.Errorf("unexpected heartbeat decision for age %v", tc.age)
		}
	}
	if !heartbeatDue(now, time.Time{}) {
		t.Fatal("missing committed state skipped a heartbeat")
	}
}
