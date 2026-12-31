//go:build mmsdocs

package transport

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
	"github.com/gorilla/websocket"
)

// This client always uses our httptest server and the disposable identity
// provider. Keep raw request bodies, proof strings and chat out of test logs.
type fields map[string]any

type protocolRun struct {
	t           *testing.T
	inputs      map[string]fields
	records     []fields
	connections int
}

type protocolClient struct {
	*protocolRun
	origin string
	client *http.Client
	marker string
}

func (p *protocolRun) browser(host *httptest.Server) *protocolClient {
	jar, err := cookiejar.New(nil)
	if err != nil {
		p.t.Fatal(err)
	}
	client := &http.Client{
		Jar:           jar,
		Timeout:       20 * time.Second,
		Transport:     host.Client().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &protocolClient{protocolRun: p, origin: host.URL, client: client, marker: "none"}
}

func as[T any](t *testing.T, b []byte) T {
	t.Helper()
	var decoded T
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func encodeSample(t *testing.T, x any) []byte {
	t.Helper()
	data, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Use the OpenAPI body verbatim except for scenario-specific replacements.
func (c *protocolClient) start(key string, overrides fields, want int, restrictions string) (*http.Response, fields) {
	c.t.Helper()
	path, _, _ := strings.Cut(key, ":")
	method := http.MethodGet
	var data []byte
	if overrides != nil {
		method = http.MethodPost
		body, found := c.inputs[key]
		if !found {
			c.t.Fatalf("missing example for %s", key)
		}
		input := maps.Clone(body)
		maps.Copy(input, overrides)
		data = encodeSample(c.t, input)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.origin+path, bytes.NewReader(data))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Origin", c.origin)
	req.Header.Set(sessionHeader, c.marker)
	if path == "/api/notifications" {
		req.Header.Set("X-MMS-Presence", "1")
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if restrictions != "" {
		req.Header.Set(restrictionHeader, restrictions)
	}
	res, err := c.client.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	if res.StatusCode != want {
		res.Body.Close()
		c.t.Fatalf("%s %s returned %d, want %d", method, key, res.StatusCode, want)
	}
	media, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		res.Body.Close()
		c.t.Fatal(err)
	}
	if marker := res.Header.Get(sessionHeader); marker != "" {
		c.marker = marker
	}
	headers := map[string]string{}
	for _, h := range []string{"Cache-Control", sessionHeader, "X-MMS-Client-Version", "X-MMS-Online", "X-MMS-Lobby-Post"} {
		if value := res.Header.Get(h); value != "" {
			headers[h] = value
		}
	}
	for _, cookie := range res.Cookies() {
		if !cookie.HttpOnly || cookie.Path != "/" {
			res.Body.Close()
			c.t.Fatalf("unexpected cookie policy at %s", key)
		}
	}
	record := fields{"method": method, "path": req.URL.Path, "status": want, "headers": headers, "media": media, "cookies": len(res.Cookies())}
	if req.URL.RawQuery != "" {
		record["query"] = req.URL.Query()
	}
	if data != nil {
		record["input"] = json.RawMessage(data)
		record["example"] = key
	}
	return res, record
}

func (c *protocolClient) response(key string, overrides fields, want int, restrictions string) []byte {
	c.t.Helper()
	res, record := c.start(key, overrides, want, restrictions)
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if record["media"] == "text/plain" {
		record["body"] = string(data)
	} else {
		if !json.Valid(data) {
			c.t.Fatalf("%s returned invalid JSON", key)
		}
		record["body"] = json.RawMessage(data)
	}
	c.records = append(c.records, record)
	return data
}

func (c *protocolClient) get(path string) []byte {
	c.t.Helper()
	return c.response(path, nil, 200, "")
}

func (c *protocolClient) post(key string, overrides fields) []byte {
	c.t.Helper()
	if overrides == nil {
		overrides = fields{}
	}
	return c.response(key, overrides, 200, "")
}

func (c *protocolClient) proof(intent, subject string) string {
	c.t.Helper()
	challenge := as[struct{ Nonce string }](c.t, c.post("/api/auth/google-nonce", fields{"intent": intent}))
	result := c.post("/api/auth/google-verify", fields{"intent": intent, "credential": subject + "|" + challenge.Nonce})
	return as[struct{ Proof string }](c.t, result).Proof
}

func (c *protocolClient) signUp(subject string) {
	c.t.Helper()
	c.get("/api/auth/session")
	c.post("/api/auth/signup", fields{"proof": c.proof("signup", subject)})
}

func (c *protocolClient) stream(path, restrictions string) func() []byte {
	c.t.Helper()
	res, record := c.start(path, nil, 200, restrictions)
	c.t.Cleanup(func() { res.Body.Close() })
	if record["media"] != "application/x-ndjson" {
		c.t.Fatalf("expected NDJSON from %s", path)
	}
	lines := bufio.NewScanner(res.Body)
	return func() []byte {
		c.t.Helper()
		for lines.Scan() {
			if len(lines.Bytes()) == 0 {
				continue
			}
			if !json.Valid(lines.Bytes()) {
				c.t.Fatalf("invalid event on %s", path)
			}
			row := maps.Clone(record)
			line := bytes.Clone(lines.Bytes())
			row["body"] = json.RawMessage(line)
			c.records = append(c.records, row)
			return line
		}
		c.t.Fatalf("event stream ended on %s (%v)", path, lines.Err())
		return nil
	}
}

func TestDocumentedProtocol(t *testing.T) {
	// Only the Python checker handles YAML. It receives the synthetic
	// exchanges over stdin, without a listener, log or capture file.
	validator := func(args ...string) *exec.Cmd {
		return exec.CommandContext(t.Context(), "python3", append([]string{"-B", "../../tests/protocol.py"}, args...)...)
	}
	examples, err := validator("--examples").Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			t.Log(string(e.Stderr))
		}
		t.Fatal(err)
	}
	p := protocolRun{t: t, inputs: as[map[string]fields](t, examples)}
	server, host := connectionExampleServer(t)
	player, guest, admin, peer := p.browser(host), p.browser(host), p.browser(host), p.browser(host)
	player.get("/livez")
	player.get("/healthz")
	player.post("/api/presence", nil)
	player.post("/api/notifications:visitor", nil)
	player.response("/api/notifications:member", fields{}, 401, "")
	player.response("/api/profile", nil, 401, "")
	player.signUp("Maple")
	player.post("/api/auth/language", nil)
	player.post("/api/auth/setup", fields{"proof": player.proof("setup", "Maple")})
	player.post("/api/auth/link", fields{"proof": player.proof("link", "MapleTwo")})
	player.post("/api/auth/password", nil)
	player.post("/api/auth/reset", fields{"proof": player.proof("recover", "MapleTwo"), "newPassword": "example-only-password"})
	player.post("/api/auth/login", nil)
	player.post("/api/auth/logout", nil)
	oldView := *player
	player.post("/api/auth/google", fields{"proof": player.proof("login", "MapleTwo")})
	// An older tab sees the new cookie but still has the signed-out marker.
	oldView.response("/api/profile", nil, 409, "")
	oldView.response("/api/notifications:visitor", fields{}, 409, "")
	player.post("/api/auth/avatar", nil)
	player.response("/api/shop/buy", fields{"expectedPrice": 1}, 409, "")
	player.post("/api/shop/buy", nil)
	peer.signUp("Birch")
	guest.get("/api/auth/session")
	guest.post("/api/auth/guest", fields{"name": "Visitor"})
	admin.signUp("Cedar")
	opts := server.options
	opts.Account.AdminID = as[struct{ AccountID string }](t, admin.get("/api/profile")).AccountID
	operator := New(server.db, opts)
	defer operator.Shutdown(t.Context())
	console := httptest.NewServer(operator)
	defer console.Close()
	admin.origin = console.URL
	p.inboxExamples(admin, player, guest)
	p.playExamples(server, player, guest, peer)
	p.reviewExamples(admin, guest)

	// Add one synthetic high score through the normal settlement path.
	id := as[struct{ AccountID string }](t, player.get("/api/profile")).AccountID
	at := time.Now().UnixMilli()
	match := account.Match{At: at, RoomType: "quick", GameMode: "normal", Capacity: 2, Level: "normal",
		Opponent: "Example", Outcome: "win", Reason: "score", Score: 100_000}
	if err := server.db.Run(t.Context(), func(tx storage.Tx) error { return account.Record(tx, map[string]account.Match{id: match}) }); err != nil {
		t.Fatal(err)
	}
	const wing = "decoration:robot"
	before := as[account.Stats](t, player.get("/api/profile"))
	player.get("/api/profile?view=perks")
	if before.PendingPerks[wing] != at || before.Coins == nil {
		t.Fatal("missing reward notice after settlement")
	}
	player.post("/api/perks/ack", fields{"pendingPerks": fields{wing: at}})
	player.get("/api/profile?view=perks")
	after := as[account.Stats](t, player.post("/api/perks/claim", fields{"id": wing}))
	if after.Inventory[wing].GrantedAt == 0 || after.Coins == nil || *after.Coins != *before.Coins+5 {
		t.Fatal("claim did not grant both the item and coins")
	}
	player.post("/api/auth/delete:password", nil)
	peer.post("/api/auth/delete:google", fields{"proof": peer.proof("delete", "Birch")})
	check := validator()
	check.Stdin = bytes.NewReader(encodeSample(t, p.records))
	out, err := check.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatal(err)
	}
}

func (p *protocolRun) inboxExamples(admin, player, guest *protocolClient) {
	t := p.t
	const guestCheck = "/api/notifications:guest"
	const memberCheck = "/api/notifications:member"
	visitor := as[notificationReply](t, guest.post(guestCheck, nil))
	start := as[notificationReply](t, player.post(memberCheck, nil))
	member := player.stream("/api/inbox/events", "0:0")
	public := guest.stream("/api/announcements/events", "")
	member()
	public()
	admin.post("/api/auth/announcement:standard", nil)
	member()
	announcement := as[account.InboxEntry](t, public())
	seen := as[notificationReply](t, guest.post(guestCheck, fields{"cursor": visitor.Cursor}))
	current := as[notificationReply](t, player.post(memberCheck, fields{"cursor": start.Cursor}))
	if len(seen.Events) != 1 || current.Inbox == nil || !current.Inbox.Pending || current.Inbox.Unread != 1 {
		t.Fatal("notification snapshot and live delivery disagree")
	}
	player.get("/api/announcements/latest")
	popup := as[account.Notice](t, player.post("/api/inbox/claim", nil))
	if popup.Entry == nil || popup.Entry.AnnouncementKey != announcement.AnnouncementKey {
		t.Fatal("missing matching publication")
	}
	second := as[account.Notice](t, player.post("/api/inbox/claim", nil))
	if second.Entry != nil || second.RetryMS <= 0 {
		t.Fatal("second claim did not wait for the first lease")
	}
	player.post("/api/inbox/ack", fields{"id": popup.Entry.ID, "token": popup.Token})
	if box := as[account.Inbox](t, player.get("/api/inbox")); box.ReadThrough != 0 {
		t.Fatal("acknowledgment changed the read position")
	}
	player.post("/api/inbox/read", fields{"id": popup.Entry.ID})
	admin.get("/api/announcements")
	admin.post("/api/announcements/delete", fields{"key": announcement.AnnouncementKey})
	guest.post(guestCheck, fields{"cursor": seen.Cursor})
	if as[account.InboxEntry](t, public()).Removed != announcement.AnnouncementKey {
		t.Fatal("missing withdrawal")
	}
	admin.post("/api/auth/announcement:live", nil)
	admin.post("/api/auth/announcement:timed", fields{"deliveryUntil": time.Now().Add(30 * time.Minute).UnixMilli()})
	if as[account.InboxEntry](t, public()).DeliveryUntil == 0 {
		t.Fatal("missing timed delivery")
	}
	admin.post("/api/auth/recipient", nil)
	admin.post("/api/auth/gift", nil)
	admin.post("/api/auth/gift-coins", nil)
	admin.post("/api/auth/gift-coins", nil)
	admin.post("/api/auth/message", nil)
	box := as[account.Inbox](t, player.get("/api/inbox"))
	var coins, items, messages int
	for _, entry := range box.Entries {
		coins += entry.Coins
		if entry.Item == p.inputs["/api/auth/gift"]["item"] {
			items++
		}
		if entry.Text == p.inputs["/api/auth/message"]["text"] {
			messages++
		}
	}
	if items != 1 || messages != 1 || float64(coins) != p.inputs["/api/auth/gift-coins"]["amount"] {
		t.Fatal("missing delivery or repeated credit")
	}
	player.response("/api/inbox/events", nil, 200, "1:1")
}

type protocolSeat struct {
	*protocolRun
	socket *websocket.Conn
	id     int
	state  *game.Snapshot
}

func (c *protocolClient) seat(mode string, options fields) *protocolSeat {
	c.t.Helper()
	endpoint, err := url.Parse(c.origin)
	if err != nil {
		c.t.Fatal(err)
	}
	dialer := websocket.Dialer{Jar: c.client.Jar, HandshakeTimeout: 8 * time.Second}
	conn, _, err := dialer.DialContext(c.t.Context(), "ws://"+endpoint.Host+"/ws", http.Header{"Origin": {c.origin}})
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { conn.Close() })
	c.connections++
	seat := &protocolSeat{c.protocolRun, conn, c.connections, nil}
	join := fields{"type": "join", "mode": mode, "sessionMarker": c.marker,
		"boardDeltas": true, "compactCells": true, "resultDeltas": true,
		"eventDeltas": true, "playerDeltas": true, "chatDeltas": true}
	maps.Copy(join, options)
	seat.write("Join", join)
	if join["resultAction"] == "leave" {
		seat.read("left")
		return seat
	}
	seat.read("welcome")
	seat.read("state")
	return seat
}

func (s *protocolSeat) write(kind string, input fields) {
	s.t.Helper()
	data := encodeSample(s.t, input)
	if err := s.socket.WriteMessage(websocket.TextMessage, data); err != nil {
		s.t.Fatal(err)
	}
	s.records = append(s.records, fields{"socket": s.id, "kind": kind, "body": json.RawMessage(data)})
}

func (s *protocolSeat) do(action string, options fields) {
	s.t.Helper()
	data := fields{"type": action}
	v := s.state
	switch action {
	case "ping", "leave", "any":
	case "resign":
		data["roomId"], data["round"] = v.RoomID, v.Round
	default:
		data["roomId"], data["phase"], data["round"] = v.RoomID, v.Phase, v.Round
	}
	if action == "settings" || action == "ready" {
		data["settingsVersion"] = v.SettingsVersion
	}
	if action == "settings" || action == "startAI" || action == "chat" {
		data["roster"] = v.Roster
	}
	maps.Copy(data, options)
	s.write("Action", data)
}

func (s *protocolSeat) read(want string) outgoing {
	s.t.Helper()
	if err := s.socket.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		s.t.Fatal(err)
	}
	kind, data, err := s.socket.ReadMessage()
	if err != nil {
		s.t.Fatalf("reading %s: %v", want, err)
	}
	msg := as[outgoing](s.t, data)
	if kind != websocket.TextMessage || msg.Type != want {
		s.t.Fatalf("wanted %s, got %s (code %s, reason %s)", want, msg.Type, msg.Code, msg.Reason)
	}
	s.records = append(s.records, fields{"socket": s.id, "kind": "ServerFrame", "body": json.RawMessage(data)})
	if msg.Type == "welcome" {
		s.state = nil
	}
	if msg.State != nil {
		if n := msg.State.KeepChat; n > 0 {
			if s.state == nil || n > len(s.state.Chat) || len(msg.State.Chat) == 0 || n+len(msg.State.Chat) > 30 {
				s.t.Fatal("chat update without a baseline")
			}
			msg.State.Chat = append(slices.Clone(s.state.Chat[len(s.state.Chat)-n:]), msg.State.Chat...)
		} else if msg.State.Chat == nil && s.state != nil {
			msg.State.Chat = s.state.Chat
		}
		if msg.State.PartialPlayers {
			if s.state == nil || s.state.Phase != game.PhasePlaying || s.state.Round != msg.State.Round || s.state.Roster != msg.State.Roster {
				s.t.Fatal("player update without a baseline")
			}
			players := append([]game.Player(nil), s.state.Players...)
			for _, change := range msg.State.Players {
				for i, player := range players {
					if change.ID == player.ID {
						players[i] = change
					}
				}
			}
			msg.State.Players = players
		}
		s.state = msg.State
	}
	return msg
}

func (s *protocolSeat) leave() {
	s.t.Helper()
	s.do("leave", nil)
	s.read("left")
}

func (p *protocolRun) playExamples(server *Server, player, guest, peer *protocolClient) {
	t := p.t
	a := guest.seat("quick", fields{"capacity": 2, "gameMode": "normal", "level": "mega"})
	a.do("ping", nil)
	a.read("pong")
	a.do("any", nil)
	if a.read("error").Reason != "no_open_room" {
		t.Fatal("expected empty search")
	}
	b := player.seat("any", nil)
	a.read("state")
	room := a.state.RoomID
	both := func() {
		t.Helper()
		a.read("state")
		b.read("state")
		if a.state.Seq != b.state.Seq || b.state.RoomID != room {
			t.Fatal("the two players are out of sync")
		}
	}
	a.do("chat", fields{"text": "Hello 🐾"})
	both()
	line := b.state.Chat[0]
	player.post("/api/chat/block", fields{"roomId": room, "messageId": line.ID})
	both()
	blocks := as[struct{ Blocks []game.ChatBlock }](t, player.get("/api/chat/blocks"))
	if len(blocks.Blocks) != 1 || b.state.Chat == nil || len(b.state.Chat) != 0 {
		t.Fatal("expected a private chat reset")
	}
	player.post("/api/chat/unblock", fields{"roomId": room, "blockId": blocks.Blocks[0].ID})
	both()
	a.do("chat", fields{"text": "Sample line"})
	both()
	chat := b.state.Chat
	if b.state.KeepChat != 1 || len(chat) != 2 || chat[0] != line {
		t.Fatal("expected one retained row after the unblock")
	}
	player.post("/api/chat/report", fields{"roomId": room, "messageId": chat[len(chat)-1].ID})
	both() // The example also blocks the reported player.
	a.do("ready", fields{"ready": true})
	both()
	b.do("ready", fields{"ready": true})
	both()
	if b.state.CountdownMsLeft <= 0 {
		t.Fatal("missing countdown")
	}
	both()
	if a.state.Phase != "playing" || a.state.Delta || b.state.Delta || a.state.Width != 100 {
		t.Fatal("missing first complete board")
	}
	p.boardExamples(server, a, b, both)
	b.do("returnWaiting", nil)
	both()
	a.leave()
	b.read("state")
	b.do("settings", fields{"settings": fields{"capacity": 4, "level": "hard", "gameMode": "hardcore"}})
	b.read("state")
	b.do("startAI", fields{"botCount": 3, "botLevel": 10})
	b.read("state")
	if len(b.state.Players) != 4 || b.state.CountdownMsLeft == 0 {
		t.Fatal("missing bot votes")
	}
	b.do("ready", fields{"ready": false})
	b.read("state")
	b.leave()
	p.additionalRooms(player, peer)
}

func (p *protocolRun) boardExamples(server *Server, a, b *protocolSeat, both func()) {
	t := p.t
	// Only the fixture can inspect hidden cells. These coordinates stay
	// inside this test and never appear in the documentation.
	var stored game.Room
	if ok, err := server.db.Get(t.Context(), "mms_rooms/"+a.state.RoomID, &stored); err != nil || !ok {
		t.Fatal("missing test board", err)
	}
	mine, safe := -1, -1
	for i, cell := range stored.Board {
		if cell.Mine && mine < 0 {
			mine = i
		}
		if !cell.Mine && !cell.IsOpen() && cell.Value > 0 && safe < 0 {
			safe = i
		}
	}
	if mine < 0 || safe < 0 {
		t.Fatal("no suitable test cells")
	}
	tile := func(i int) fields { return fields{"x": i % a.state.Width, "y": i / a.state.Width} }
	a.do("chord", tile(safe)) // Correct shape, illegal on a covered cell.
	if a.read("error").Code != "rule" {
		t.Fatal("expected rejected chord")
	}
	for _, state := range []string{"flag", "question", "", "question"} {
		mark := tile(safe)
		mark["state"] = state
		a.do("mark", mark)
		both()
		if !a.state.Delta || !b.state.Delta || len(a.state.Marks) != 1 || a.state.Marks[0].State != state || len(b.state.Marks) != 0 {
			t.Fatal("private mark projection")
		}
	}
	a.do("reveal", tile(safe))
	both()
	if len(a.state.Marks) != 1 || a.state.Marks[0].State != "" || len(b.state.Revealed) != 1 || b.state.Players[0].LastOpen == nil {
		t.Fatal("safe open did not clear the mark")
	}
	// When there is a covered zero with a covered neighbor, prevent the
	// initial flood from reaching that neighbor. Unflag and chord the zero.
	for i, cell := range stored.Board {
		if cell.Mine || cell.IsOpen() || cell.Value != 0 || i%a.state.Width == 0 || i-1 == safe ||
			stored.Board[i-1].IsOpen() {
			continue
		}
		mark := tile(i - 1)
		mark["state"] = "flag"
		a.do("mark", mark)
		both()
		a.do("reveal", tile(i))
		both()
		before := a.state.RevealedSafe
		mark["state"] = ""
		a.do("mark", mark)
		both()
		a.do("chord", tile(i))
		both()
		if b.state.RevealedSafe <= before || b.state.Players[0].LastOpen.Index != i {
			t.Fatal("zero chord did not reach the previously flagged neighbor")
		}
		break
	}
	seq := b.state.Players[0].LastOpen.Seq
	a.do("reveal", tile(mine))
	both()
	if len(a.state.Revealed) != 1 || a.state.Revealed[0].Value != -1 || a.state.StunMsLeft <= 0 ||
		b.state.StunMsLeft != 0 || len(b.state.Revealed) != 0 || len(b.state.RevealedData) != 0 ||
		b.state.Players[0].MineHits != 1 || b.state.Players[0].LastOpen.Seq != seq {
		t.Fatal("mine projection")
	}
	a.do("resign", nil)
	both()
	if b.state.Phase != "ended" || b.state.Delta || len(b.state.Revealed) != 0 ||
		len(b.state.RevealedData) != 3*(b.state.RevealedSafe+b.state.MineCount) {
		t.Fatal("incomplete final board")
	}
	b.do("chat", fields{"text": "Good game"})
	both()
	for _, view := range []*protocolSeat{a, b} {
		s := view.state
		if s.Phase != "ended" || !s.Delta || len(s.Revealed) != 0 || len(s.RevealedData) != 0 || len(s.Marks) != 0 ||
			s.Result == nil || len(s.Chat) == 0 || s.Chat[len(s.Chat)-1].Text != "Good game" {
			t.Fatal("expected result chat with unchanged board")
		}
	}
}

func (p *protocolRun) additionalRooms(player, peer *protocolClient) {
	t := p.t
	// A successful queue switch emits a second welcome on the same socket.
	first := player.seat("quick", fields{"level": "easy"})
	switcher := peer.seat("quick", fields{"gameMode": "hardcore"})
	switcher.do("any", nil)
	if switcher.read("welcome").RoomID != first.state.RoomID {
		t.Fatal("wrong destination on switch")
	}
	switcher.read("state")
	first.read("state")
	switcher.leave()
	first.read("state")
	first.leave()

	host := player.seat("create", nil)
	invite := fields{"room": host.state.RoomID}
	other := peer.seat("join", invite)
	host.read("state")
	other.socket.Close()
	host.read("state")
	back := peer.seat("resume", invite)
	host.read("state")
	back.leave()
	host.read("state")
	host.leave()
	practice := peer.seat("practice", fields{"capacity": 1, "level": "easy", "keepPractice": true})
	original := practice.state
	if original.PracticeVersion == 0 {
		t.Fatal("practice cannot be suspended")
	}
	practice.socket.Close()
	practice = peer.seat("resume", fields{"room": original.RoomID, "keepPractice": true, "practiceVersion": original.PracticeVersion})
	if practice.state.PracticeVersion <= original.PracticeVersion || practice.state.Delta ||
		practice.state.Round != original.Round || !slices.Equal(practice.state.Revealed, original.Revealed) ||
		!bytes.Equal(practice.state.RevealedData, original.RevealedData) {
		t.Fatal("practice resume did not restore the same board")
	}
	practice.do("resign", nil)
	practice.read("state")
	if !practice.state.SoloResult {
		t.Fatal("practice result cannot pause")
	}
	practice.socket.Close()
	result := peer.seat("resume", fields{"room": practice.state.RoomID, "resultSeq": practice.state.Seq})
	if !result.state.SoloResult || result.state.ElapsedMs != practice.state.ElapsedMs {
		t.Fatal("resumed a different result")
	}
	result.socket.Close()
	restart := peer.seat("resume", fields{"room": result.state.RoomID, "resultSeq": result.state.Seq, "resultAction": "ready"})
	if restart.state.Phase != "playing" || restart.state.Round != result.state.Round+1 || restart.state.Delta {
		t.Fatal("restart did not start with the new full board")
	}
	restart.do("resign", nil)
	restart.read("state")
	restart.socket.Close()
	peer.seat("resume", fields{"room": restart.state.RoomID, "resultSeq": restart.state.Seq, "resultAction": "leave"})
}

func (p *protocolRun) reviewExamples(admin, guest *protocolClient) {
	t := p.t
	list := as[struct{ Reports []account.ChatReport }](t, admin.get("/api/reports"))
	if len(list.Reports) != 1 || !list.Reports[0].TargetGuest {
		t.Fatal("missing guest report")
	}
	id := list.Reports[0].ID
	admin.post("/api/reports/review", fields{"id": id})
	admin.post("/api/reports/delete", fields{"id": id})
	active := as[struct{ Restrictions []account.ActiveRestriction }](t, admin.get("/api/restrictions"))
	if len(active.Restrictions) != 1 {
		t.Fatal("expected active decision after report deletion")
	}
	who := as[struct{ User publicUser }](t, guest.get("/api/auth/session")).User
	if len(who.Restrictions) == 0 || who.MuteUntil == 0 || who.SuspendUntil == 0 {
		t.Fatal("missing notice")
	}
	pair := fmt.Sprintf("%d:%d", who.MuteUntil, who.SuspendUntil)
	guest.post("/api/notifications:guest", fields{"restrictions": pair})
	const path = "/api/restrictions/events"
	next := guest.stream(path, pair)
	if as[struct{ AccessChanged bool }](t, next()).AccessChanged {
		t.Fatal("stale access")
	}
	row := active.Restrictions[0]
	lift := fields{"targetId": row.TargetID, "version": row.Version, "mute": true}
	admin.post("/api/restrictions/lift", lift)
	if !as[struct{ AccessChanged bool }](t, next()).AccessChanged {
		t.Fatal("missing lift")
	}
	guest.response(path, nil, 200, pair)
	guest.post("/api/notifications:guest", fields{"restrictions": pair})
	admin.response("/api/restrictions/lift", lift, 409, "")
}
