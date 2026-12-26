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
)

func TestAdminAnnouncementDelivery(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Sender", "1234567890", nil)
	_, online := signup(t, plain, "Online", "1234567890", nil)
	_, offline := signup(t, plain, "Offline", "1234567890", nil)
	request(t, plain, "/api/auth/logout", "{}", offline, 200)
	_, guest := request(t, plain, "/api/auth/guest", `{"name":"Sender"}`, nil, 200)

	session, err := s.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	opts := s.options
	opts.Account.AdminID = session.ID
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	server := httptest.NewServer(configured)
	defer server.Close()

	const path = "/api/auth/announcement"
	const body = `{"text":"  Update!\r\n점검 안내  "}`
	request(t, plain, path, body, admin, 403)
	request(t, server, path, body, nil, 401)
	for _, cookie := range []*http.Cookie{online, guest} {
		request(t, server, path, body, cookie, 403)
	}
	request(t, server, path, `{"name":"Online","text":"private"}`, admin, 400)
	request(t, server, path, `{"item":"left:fish","text":"gift"}`, admin, 400)
	request(t, server, path, `{"text":" "}`, admin, 400)
	request(t, server, path, `{"text":"`+strings.Repeat("가", 501)+`"}`, admin, 400)
	request(t, server, "/api/auth/message", body, admin, 400)

	// Observe the live notification from another instance sharing the database.
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", plain.URL+"/api/inbox/events", nil)
	req.AddCookie(online)
	res, err := plain.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	stream := json.NewDecoder(res.Body)
	stream.DisallowUnknownFields()
	check := func(want account.InboxStatus) {
		t.Helper()
		var got account.InboxStatus
		if err := stream.Decode(&got); err != nil || got != want {
			t.Fatalf("inbox stream got %+v, want %+v, err %v", got, want, err)
		}
	}
	check(account.InboxStatus{})
	request(t, server, path, body, admin, 200)
	check(account.InboxStatus{Latest: 1, Unread: 1, Pending: true})
	claim, _ := request(t, plain, "/api/inbox/claim", "{}", online, 200)
	var n account.Notice
	if err := json.Unmarshal(claim, &n); err != nil || n.Entry == nil || !n.Entry.Announcement ||
		n.Entry.Text != "Update!\n점검 안내" || n.Entry.ID != 1 || n.Token == "" {
		t.Fatalf("unexpected announcement: %s", claim)
	}
	request(t, server, "/api/inbox/ack", fmt.Sprintf(`{"id":1,"token":%q}`, n.Token), online, 200)
	check(account.InboxStatus{Latest: 1, Unread: 1})
	request(t, plain, "/api/inbox/read", `{"id":1}`, online, 200)
	check(account.InboxStatus{Latest: 1})

	inbox := func(cookie *http.Cookie) account.Inbox {
		t.Helper()
		raw, _ := request(t, plain, "/api/inbox", "", cookie, 200)
		var box account.Inbox
		if err := json.Unmarshal(raw, &box); err != nil {
			t.Fatal(err)
		}
		return box
	}
	_, offline = request(t, plain, "/api/auth/login", `{"name":"Offline","password":"1234567890"}`, nil, 200)
	claim, _ = request(t, plain, "/api/inbox/claim", "{}", offline, 200)
	var queued account.Notice
	if err := json.Unmarshal(claim, &queued); err != nil || queued.Entry == nil || *queued.Entry != *n.Entry ||
		queued.Token == "" || queued.Token == n.Token {
		t.Fatalf("expected independent pending announcement: %s", claim)
	}
	for _, cookie := range []*http.Cookie{offline, admin} {
		if box := inbox(cookie); box.ReadThrough != 0 || len(box.Entries) != 1 || box.Entries[0] != *n.Entry {
			t.Fatalf("expected independent unread copy: %+v", box)
		}
	}
	_, later := signup(t, plain, "Later", "1234567890", nil)
	request(t, server, "/api/auth/message", `{"name":"Offline","text":"only you"}`, admin, 200)
	if box := inbox(offline); len(box.Entries) != 2 || box.Entries[0].Announcement || box.Entries[0].Text != "only you" {
		t.Fatalf("unexpected private message: %+v", box)
	}
	if box := inbox(later); len(box.Entries) != 0 {
		t.Fatalf("new account received earlier or private messages: %+v", box)
	}
	text := strings.Repeat("가", 500)
	request(t, server, path, `{"text":"`+text+`"}`, admin, 200)
	check(account.InboxStatus{Latest: 2, Unread: 1, Pending: true})
	if box := inbox(later); len(box.Entries) != 1 || !box.Entries[0].Announcement || box.Entries[0].Text != text {
		t.Fatalf("new account did not receive its first announcement: %+v", box)
	}
}
