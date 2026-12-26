package transport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/gorilla/websocket"
)

func postChatLine(t *testing.T, c *websocket.Conn, room, text string) game.ChatMessage {
	t.Helper()
	send(t, c, fmt.Sprintf(`{"type":"chat","roomId":%q,"text":%q}`, room, text))
	chat := message(t, c, "state").State.Chat
	if len(chat) == 0 || chat[len(chat)-1].Text != text {
		t.Fatalf("missing sent chat: %+v", chat)
	}
	return chat[len(chat)-1]
}

func TestChatReportReview(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	_, admin := signup(t, server, "Moderator", "1234567890", nil)
	_, player := signup(t, server, "Player", "1234567890", nil)
	_, reporter := request(t, server, "/api/auth/guest", `{"name":"Visitor"}`, nil, 200)
	id := func(cookie *http.Cookie) string {
		t.Helper()
		session, err := s.accounts.Session(t.Context(), cookie.Value)
		if err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	// Review from a different instance with the administrator configured.
	opts := s.options
	opts.Account.AdminID = id(admin)
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	console := httptest.NewServer(configured)
	defer console.Close()

	const reports, review, file = "/api/reports", "/api/reports/review", "/api/chat/report"
	request(t, server, reports, "", admin, 403)
	request(t, console, reports, "", nil, 401)
	request(t, console, reports, "", reporter, 403)
	request(t, console, reports, "", player, 403)
	a, w := join(t, server, player, "create", "")
	message(t, a, "state")
	old := postChatLine(t, a, w.RoomID, "before joining")
	b, _ := join(t, server, reporter, "join", w.RoomID)
	message(t, a, "state")
	message(t, b, "state")
	before := postChatLine(t, b, w.RoomID, "hello")
	message(t, a, "state")
	target := postChatLine(t, a, w.RoomID, "first <b>line</b>")
	message(t, b, "state")
	after := postChatLine(t, b, w.RoomID, "please stop")
	message(t, a, "state")

	body := func(id uint64) string {
		return fmt.Sprintf(`{"roomId":%q,"messageId":%d,"reason":" spam "}`, w.RoomID, id)
	}
	request(t, server, file, body(target.ID), nil, 401)
	request(t, server, file, body(target.ID), admin, 404) // No seat.
	request(t, server, file, body(old.ID), reporter, 404)
	request(t, server, file, body(target.ID+100), reporter, 404)
	request(t, server, file, body(before.ID), reporter, 400)
	forged := strings.TrimSuffix(body(target.ID), "}") + `,"targetId":"someone","messages":[]}`
	request(t, server, file, forged, reporter, 400)
	request(t, server, file, body(target.ID), reporter, 200)
	request(t, server, file, body(target.ID), reporter, 409)
	next := postChatLine(t, a, w.RoomID, "later message")
	message(t, b, "state")
	request(t, server, file, body(next.ID), reporter, 200)
	send(t, a, `{"type":"leave"}`)
	message(t, a, "left")
	message(t, b, "state")
	send(t, b, `{"type":"leave"}`)
	message(t, b, "left")

	// The room is gone. Both reports retain the messages the reporter could
	// see at filing time, excluding earlier and later chat.
	data, _ := request(t, console, reports, "", admin, 200)
	var list struct{ Reports []account.ChatReport }
	if err := json.Unmarshal(data, &list); err != nil || len(list.Reports) != 2 {
		t.Fatalf("missing reports: %s", data)
	}
	one, two := list.Reports[0], list.Reports[1]
	if one.MessageID != target.ID {
		one, two = two, one
	}
	if one.MessageID != target.ID || two.MessageID != next.ID || one.ID == "" || one.ID == two.ID ||
		one.RoomID != w.RoomID || one.TargetID != id(player) || one.TargetName != "Player" || one.TargetGuest ||
		one.ReporterID != id(reporter) || one.ReporterName != "Visitor" || !one.ReporterGuest ||
		one.Reason != "spam" || one.ReviewedAt != 0 || len(one.Messages) != 3 || len(two.Messages) != 4 {
		t.Fatalf("incorrect report identities or context: %s", data)
	}
	for i, want := range []game.ChatMessage{before, target, after} {
		got := one.Messages[i]
		if got.ID != want.ID || got.Text != want.Text || got.SentAt != want.SentAt || got.Name != want.Name || got.PlayerID != want.PlayerID {
			t.Fatalf("changed evidence: %+v, want %+v", got, want)
		}
	}

	decision := func(id string, mute, suspend int) string {
		return fmt.Sprintf(`{"id":%q,"muteMinutes":%d,"suspendMinutes":%d}`, id, mute, suspend)
	}
	mute := decision(one.ID, 90, 0)
	request(t, console, review, mute, reporter, 403)
	request(t, console, review, mute, player, 403)
	request(t, console, review, fmt.Sprintf(`{"id":%q,"muteMinutes":0}`, one.ID), admin, 400)
	request(t, console, review, decision(one.ID, -1, 0), admin, 400)
	request(t, console, review, decision(one.ID, 0, 525601), admin, 400)
	const login = `{"name":"Player","password":"1234567890"}`
	_, second := request(t, server, "/api/auth/login", login, nil, 200)
	a, w = join(t, server, second, "create", "")
	message(t, a, "state")
	request(t, console, review, mute, admin, 200)
	request(t, console, review, decision(one.ID, 0, 0), admin, 409)
	send(t, a, fmt.Sprintf(`{"type":"chat","roomId":%q,"text":"muted"}`, w.RoomID))
	if msg := message(t, a, "error"); msg.Code != "rule" || msg.Error != account.ErrChatMuted.Error() {
		t.Fatal("mute did not reach an existing socket", msg)
	}
	send(t, a, `{"type":"ready"}`)
	if state := message(t, a, "state").State; !state.Players[0].Ready || len(state.Chat) != 0 {
		t.Fatal("mute prevented play or published the blocked line")
	}

	data, _ = request(t, console, review, decision(two.ID, 180, 30), admin, 200)
	var result struct{ Report account.ChatReport }
	if err := json.Unmarshal(data, &result); err != nil || result.Report.ReviewedAt == 0 ||
		result.Report.MuteUntil-result.Report.ReviewedAt != (180*time.Minute).Milliseconds() ||
		result.Report.SuspendUntil-result.Report.ReviewedAt != (30*time.Minute).Milliseconds() {
		t.Fatalf("wrong combined deadlines: %s", data)
	}
	if msg := message(t, a, "error"); msg.Code != "session" {
		t.Fatal("suspension did not revoke existing socket", msg)
	}
	for _, cookie := range []*http.Cookie{player, second} {
		request(t, server, "/api/profile", "", cookie, 401)
	}
	request(t, server, "/api/auth/login", login, nil, 403)
}

func TestChatBlocksAcrossRooms(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	_, viewer := signup(t, server, "Player", "1234567890", nil)
	_, guest := request(t, server, "/api/auth/guest", `{"name":"Visitor"}`, nil, 200)
	target, err := s.accounts.Session(t.Context(), guest.Value)
	if err != nil {
		t.Fatal(err)
	}
	const blocks, unblock, file = "/api/chat/blocks", "/api/chat/unblock", "/api/chat/report"
	a, w := join(t, server, guest, "create", "")
	message(t, a, "state")
	b, _ := join(t, server, viewer, "join", w.RoomID)
	message(t, a, "state")
	message(t, b, "state")
	line := postChatLine(t, a, w.RoomID, "visible")
	message(t, b, "state")
	block := fmt.Sprintf(`{"roomId":%q,"messageId":%d}`, w.RoomID, line.ID)
	request(t, server, "/api/chat/block", block, guest, 400)
	request(t, server, "/api/chat/block", block, viewer, 200)
	if chat := message(t, b, "state").State.Chat; chat == nil || len(chat) != 0 {
		t.Fatal("blocking did not clear visible transcript")
	}
	message(t, a, "state")
	data, _ := request(t, server, blocks, "", viewer, 200)
	var list struct{ Blocks []game.ChatBlock }
	if err := json.Unmarshal(data, &list); err != nil || len(list.Blocks) != 1 || list.Blocks[0].Name != "Visitor" ||
		!list.Blocks[0].Guest || list.Blocks[0].ID == "" || strings.Contains(string(data), target.ID) {
		t.Fatalf("unexpected block list or exposed identity: %s", data)
	}
	empty := func(cookie *http.Cookie) {
		t.Helper()
		data, _ := request(t, server, blocks, "", cookie, 200)
		if strings.TrimSpace(string(data)) != `{"blocks":[]}` {
			t.Fatalf("expected private empty list: %s", data)
		}
	}
	empty(guest)
	send(t, a, `{"type":"leave"}`)
	message(t, a, "left")
	message(t, b, "state")
	send(t, b, `{"type":"leave"}`)
	message(t, b, "left")

	// Swap seats in a new room. The block follows the sender's identity.
	b, w = join(t, server, viewer, "create", "")
	message(t, b, "state")
	a, _ = join(t, server, guest, "join", w.RoomID)
	message(t, a, "state")
	message(t, b, "state")
	line = postChatLine(t, a, w.RoomID, "hidden")
	if chat := message(t, b, "state").State.Chat; len(chat) != 0 {
		t.Fatal("blocked chat leaked after switching rooms")
	}
	report := fmt.Sprintf(`{"roomId":%q,"messageId":%d,"reason":"spam","alsoBlock":true}`, w.RoomID, line.ID)
	request(t, server, file, report, viewer, 404)
	clear := fmt.Sprintf(`{"roomId":%q,"blockId":%q}`, w.RoomID, list.Blocks[0].ID)
	request(t, server, unblock, clear, guest, 400)
	request(t, server, unblock, clear, viewer, 200)
	message(t, a, "state")
	message(t, b, "state")
	empty(viewer)
	next := postChatLine(t, a, w.RoomID, "visible again")
	if chat := message(t, b, "state").State.Chat; len(chat) == 0 || chat[len(chat)-1] != next {
		t.Fatal("unblocked player was still hidden")
	}
	report = fmt.Sprintf(`{"roomId":%q,"messageId":%d,"reason":"spam","alsoBlock":true}`, w.RoomID, next.ID)
	request(t, server, file, strings.Replace(report, "spam", " ", 1), viewer, 400)
	empty(viewer)
	request(t, server, file, report, viewer, 200)
	if chat := message(t, b, "state").State.Chat; chat == nil || len(chat) != 0 {
		t.Fatal("combined report and block did not hide sender")
	}
}
