package transport

import (
	"context"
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
	a, w := join(t, server, player, "quick", "")
	message(t, a, "state")
	old := postChatLine(t, a, w.RoomID, "before joining")
	b, _ := join(t, server, reporter, "quick", "")
	message(t, a, "state")
	message(t, b, "state")
	before := postChatLine(t, b, w.RoomID, "hello")
	message(t, a, "state")
	target := postChatLine(t, a, w.RoomID, "first <b>line</b>")
	message(t, b, "state")
	postChatLine(t, b, w.RoomID, "please stop")
	message(t, a, "state")
	after := postChatLine(t, a, w.RoomID, "follow-up")
	message(t, b, "state")

	body := func(id uint64) string {
		return fmt.Sprintf(`{"roomId":%q,"messageId":%d,"reason":" spam "}`, w.RoomID, id)
	}
	request(t, server, file, body(target.ID), nil, 401)
	request(t, server, file, body(target.ID), admin, 404) // No seat.
	request(t, server, file, body(old.ID), reporter, 404)
	request(t, server, file, body(target.ID+100), player, 404)
	request(t, server, file, body(before.ID), reporter, 400)
	forged := strings.TrimSuffix(body(target.ID), "}") + `,"targetId":"someone","messages":[]}`
	request(t, server, file, forged, reporter, 400)
	request(t, server, file, body(target.ID), reporter, 200)
	request(t, server, file, body(target.ID), reporter, 409)
	next := postChatLine(t, a, w.RoomID, "later message")
	message(t, b, "state")
	request(t, server, file, body(next.ID), reporter, 200)
	request(t, server, file, body(after.ID), reporter, 200)
	send(t, a, `{"type":"leave"}`)
	message(t, a, "left")
	message(t, b, "state")
	send(t, b, `{"type":"leave"}`)
	message(t, b, "left")

	// Only the target's visible messages at filing time survive in evidence.
	data, _ := request(t, console, reports, "", admin, 200)
	var list struct{ Reports []account.ChatReport }
	if err := json.Unmarshal(data, &list); err != nil || len(list.Reports) != 3 {
		t.Fatalf("missing reports: %s", data)
	}
	byMessage := make(map[uint64]account.ChatReport)
	for _, report := range list.Reports {
		byMessage[report.MessageID] = report
	}
	one, two, three := byMessage[target.ID], byMessage[next.ID], byMessage[after.ID]
	if one.MessageID != target.ID || two.MessageID != next.ID || one.ID == "" || one.ID == two.ID ||
		one.RoomID != w.RoomID || one.TargetID != id(player) || one.TargetName != "Player" || one.TargetGuest ||
		one.ReporterID != id(reporter) || one.ReporterName != "Visitor" || !one.ReporterGuest ||
		one.Reason != "spam" || one.ReviewedAt != 0 || len(one.Messages) != 2 || len(two.Messages) != 3 {
		t.Fatalf("incorrect report identities or context: %s", data)
	}
	for _, report := range []account.ChatReport{one, two} {
		expected := []game.ChatMessage{target, after, next}
		for i, got := range report.Messages {
			want := expected[i]
			if got.ID != want.ID || got.Text != want.Text || got.SentAt != want.SentAt || got.Name != want.Name || got.PlayerID != want.PlayerID {
				t.Fatalf("changed evidence: %+v, want %+v", got, want)
			}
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
	// Another tab is in the lobby. Alert it without sending any chat text
	// through the shared notification stream or disrupting the active game.
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/inbox/events", nil)
	req.AddCookie(player)
	req.Header.Set(sessionHeader, sessionMarker(player.Value))
	events, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Body.Close()
	stream := json.NewDecoder(events.Body)
	stream.DisallowUnknownFields()
	var status account.InboxStatus
	if err := stream.Decode(&status); err != nil || status.AccessChanged {
		t.Fatal("unexpected initial inbox status", status, err)
	}
	request(t, console, review, mute, admin, 200)
	if err := stream.Decode(&status); err != nil || status != (account.InboxStatus{AccessChanged: true}) {
		t.Fatal("missing or incorrect lobby restriction alert", status, err)
	}
	request(t, console, review, decision(one.ID, 0, 0), admin, 409)
	send(t, a, fmt.Sprintf(`{"type":"chat","roomId":%q,"text":"muted"}`, w.RoomID))
	if msg := message(t, a, "error"); msg.Code != "rule" || msg.Reason != "chat_muted" || msg.Error != account.ErrChatMuted.Error() {
		t.Fatal("mute did not reach an existing socket", msg)
	}
	send(t, a, `{"type":"ready"}`)
	if state := message(t, a, "state").State; !state.Players[0].Ready || len(state.Chat) != 0 {
		t.Fatal("mute prevented play or published the blocked line")
	}

	request(t, console, review, decision(two.ID, 0, account.MaxRestrictionMinutes+2), admin, 400)
	reason := "Repeated spam"
	action := strings.TrimSuffix(decision(two.ID, 180, 30), "}") + fmt.Sprintf(`,"actionReason":%q}`, reason)
	data, _ = request(t, console, review, action, admin, 200)
	var result struct{ Report account.ChatReport }
	if err := json.Unmarshal(data, &result); err != nil || result.Report.ReviewedAt == 0 ||
		result.Report.Reason != "" || result.Report.ActionReason != reason || len(result.Report.Messages) != 1 || result.Report.Messages[0].ID != next.ID ||
		result.Report.MuteUntil-result.Report.ReviewedAt != (180*time.Minute).Milliseconds() ||
		result.Report.SuspendUntil-result.Report.ReviewedAt != (30*time.Minute).Milliseconds() {
		t.Fatalf("wrong combined deadlines: %s", data)
	}
	if msg := message(t, a, "error"); msg.Code != "session" {
		t.Fatal("suspension did not revoke existing socket", msg)
	}
	const remove = "/api/reports/delete"
	deletion := fmt.Sprintf(`{"id":%q}`, two.ID)
	request(t, console, remove, deletion, reporter, 403)
	request(t, console, remove, deletion, admin, 200)
	request(t, console, remove, deletion, admin, 404)
	checkNotice := func(data []byte) {
		t.Helper()
		var user publicUser
		if err := json.Unmarshal(data, &user); err != nil || len(user.Restrictions) != 1 || user.Permanent ||
			user.Restrictions[0].Reason != reason || user.Restrictions[0].Message != next.Text ||
			user.Restrictions[0].SentAt != next.SentAt || user.Restrictions[0].ReviewedAt != result.Report.ReviewedAt ||
			user.MuteUntil != result.Report.MuteUntil || user.SuspendUntil != result.Report.SuspendUntil ||
			strings.Contains(string(data), "Visitor") || strings.Contains(string(data), "reporter") || strings.Contains(string(data), after.Text) {
			t.Fatalf("incorrect personal notice: %s", data)
		}
	}
	request(t, server, "/api/auth/login", `{"name":"Player","password":"wrong-password"}`, nil, 401)
	response, third := request(t, server, "/api/auth/login", login, nil, 200)
	checkNotice(response)
	for _, cookie := range []*http.Cookie{player, second, third} {
		data, _ := request(t, server, "/api/auth/session", "", cookie, 200)
		var state struct{ User json.RawMessage }
		if err := json.Unmarshal(data, &state); err != nil {
			t.Fatal(err)
		}
		checkNotice(state.User)
		request(t, server, "/api/profile", "", cookie, 200)
		request(t, server, "/api/inbox", "", cookie, 200)
		request(t, server, "/api/auth/avatar", `{}`, cookie, 200)
		dial(t, server, cookie, server.URL, "", 401)
	}
	request(t, server, "/api/auth/guest", `{}`, third, 403)
	permanent := func(minutes int) string {
		return strings.TrimSuffix(decision(three.ID, 0, minutes), "}") + `,"permanent":true}`
	}
	request(t, console, review, permanent(30), admin, 400)
	request(t, console, review, permanent(0), admin, 200)
	response, fourth := request(t, server, "/api/auth/login", login, nil, 200)
	var banned publicUser
	if err := json.Unmarshal(response, &banned); err != nil || !banned.Permanent || banned.SuspendUntil != account.PermanentSuspension ||
		len(banned.Restrictions) != 2 || banned.Restrictions[1].Message != after.Text {
		t.Fatalf("permanent suspension not shown on login: %s", response)
	}
	publicFeed, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/announcements/events", nil)
	publicFeed.AddCookie(fourth)
	publicFeed.Header.Set(sessionHeader, sessionMarker(fourth.Value))
	denied, err := server.Client().Do(publicFeed)
	if err != nil {
		t.Fatal(err)
	}
	denied.Body.Close()
	if denied.StatusCode != http.StatusForbidden {
		t.Fatalf("permanently suspended member could read lobby announcements: %d", denied.StatusCode)
	}
	for _, cookie := range []*http.Cookie{player, second, third, fourth} {
		request(t, server, "/api/auth/session", "", cookie, 200)
		request(t, server, "/api/profile", "", cookie, 403)
		request(t, server, "/api/inbox", "", cookie, 403)
		request(t, server, "/api/auth/avatar", `{}`, cookie, 403)
		dial(t, server, cookie, server.URL, "", 401)
	}

	const active, lift = "/api/restrictions", "/api/restrictions/lift"
	request(t, console, active, "", nil, 401)
	request(t, console, active, "", reporter, 403)
	request(t, server, active, "", admin, 403)
	listing, _ := request(t, console, active, "", admin, 200)
	var restrictions struct{ Restrictions []account.ActiveRestriction }
	if err := json.Unmarshal(listing, &restrictions); err != nil || len(restrictions.Restrictions) != 1 ||
		strings.Contains(string(listing), "Visitor") || strings.Contains(string(listing), "reason") ||
		strings.Contains(string(listing), next.Text) || strings.Contains(string(listing), after.Text) {
		t.Fatalf("incorrect or over-broad restriction list: %s", listing)
	}
	row := restrictions.Restrictions[0]
	if row.TargetID != one.TargetID || row.TargetGuest || row.SuspendUntil != account.PermanentSuspension ||
		row.MuteUntil != result.Report.MuteUntil || row.Version == "" {
		t.Fatalf("wrong target or deadline: %s", listing)
	}
	liftBody := fmt.Sprintf(`{"targetId":%q,"version":%q,"suspend":true,"mute":true}`, row.TargetID, row.Version)
	request(t, console, lift, liftBody, nil, 401)
	request(t, console, lift, liftBody, reporter, 403)
	request(t, server, lift, liftBody, admin, 403)
	request(t, console, lift, strings.ReplaceAll(liftBody, "true", "false"), admin, 400)
	request(t, console, lift, strings.Replace(liftBody, row.Version, strings.Repeat("f", 64), 1), admin, 409)
	request(t, console, lift, strings.Replace(liftBody, row.TargetID, "../names", 1), admin, 400)
	request(t, console, lift, liftBody, admin, 200)
	request(t, console, lift, liftBody, admin, 409)
	listing, _ = request(t, console, active, "", admin, 200)
	if strings.TrimSpace(string(listing)) != `{"restrictions":[]}` {
		t.Fatalf("restriction still listed: %s", listing)
	}
	for _, cookie := range []*http.Cookie{player, second, third, fourth} {
		request(t, server, "/api/profile", "", cookie, 200)
		fresh, err := s.accounts.Session(t.Context(), cookie.Value)
		if err != nil || fresh.MuteUntil != 0 || fresh.SuspendUntil != 0 {
			t.Fatalf("session still blocked after lift: %v", err)
		}
	}
	// A tab that slept through the lift must refresh when its stream resumes.
	req.Header.Set(restrictionHeader, fmt.Sprintf("%d:%d", row.MuteUntil, row.SuspendUntil))
	reconnected, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Body.Close()
	var missed map[string]bool
	if err := json.NewDecoder(reconnected.Body).Decode(&missed); err != nil || !missed["accessChanged"] || len(missed) != 1 {
		t.Fatal("reconnected tab missed a lift", missed, err)
	}
	resumed, welcome := join(t, server, fourth, "quick", "")
	message(t, resumed, "state")
	postChatLine(t, resumed, welcome.RoomID, "playing again")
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
	a, w := join(t, server, guest, "quick", "")
	message(t, a, "state")
	b, _ := join(t, server, viewer, "quick", "")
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
	b, w = join(t, server, viewer, "quick", "")
	message(t, b, "state")
	a, _ = join(t, server, guest, "quick", "")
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

// Both review and deletion remove the selected row from an active room,
// including clients that already received the previous transcript.
func TestModerationRemovesLiveMessage(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	_, admin := signup(t, server, "Moderator", "1234567890", nil)
	_, player := request(t, server, "/api/auth/guest", `{"name":"Player"}`, nil, 200)
	session, err := s.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	opts := s.options
	opts.Account.AdminID = session.ID
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	console := httptest.NewServer(configured)
	defer console.Close()
	a, w := join(t, server, player, "quick", "")
	message(t, a, "state")
	b, _ := join(t, server, admin, "quick", "")
	message(t, a, "state")
	message(t, b, "state")
	keep := postChatLine(t, a, w.RoomID, "not reported")
	message(t, b, "state")
	for i, action := range []string{"delete", "review", "review"} {
		line := postChatLine(t, a, w.RoomID, fmt.Sprintf("reported %d", i))
		message(t, b, "state")
		request(t, server, "/api/chat/report", fmt.Sprintf(`{"roomId":%q,"messageId":%d,"reason":"spam"}`, w.RoomID, line.ID), admin, 200)
		data, _ := request(t, console, "/api/reports", "", admin, 200)
		var list struct{ Reports []account.ChatReport }
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		var id string
		for _, report := range list.Reports {
			if report.MessageID == line.ID {
				id = report.ID
			}
		}
		if id == "" {
			t.Fatalf("missing report: %s", data)
		}
		payload := fmt.Sprintf(`{"id":%q}`, id)
		if action == "review" {
			payload = fmt.Sprintf(`{"id":%q,"muteMinutes":%d,"suspendMinutes":0}`, id, (i-1)*10)
		}
		request(t, console, "/api/reports/"+action, payload, admin, 200)
		for _, socket := range []*websocket.Conn{a, b} {
			got := message(t, socket, "state").State.Chat
			if len(got) != 1 || got[0] != keep {
				t.Fatalf("%s left incorrect live history: %+v", action, got)
			}
		}
	}
}
