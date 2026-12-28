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

func TestDeleteAnnouncements(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Sender", "1234567890", nil)
	_, member := signup(t, plain, "Online", "1234567890", nil)
	_, offline := signup(t, plain, "Offline", "1234567890", nil)
	_, guest := request(t, plain, "/api/auth/guest", "{}", nil, 200)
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

	const list = "/api/announcements"
	const remove = list + "/delete"
	const publish = "/api/auth/announcement"
	const sample = `{"key":"1"}`
	for path, body := range map[string]string{list: "", remove: sample} {
		request(t, plain, path, body, admin, 403)
		request(t, server, path, body, nil, 401)
		request(t, server, path, body, member, 403)
		request(t, server, path, body, guest, 403)
		method := http.MethodGet
		if path == remove {
			method = http.MethodPost
		}
		for _, origin := range []string{server.URL, "https://other.example"} {
			req := httptest.NewRequest(method, server.URL+path, strings.NewReader(body))
			req.AddCookie(admin)
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "application/json")
			want := http.StatusForbidden
			if origin == server.URL {
				req.Header.Set(sessionHeader, sessionMarker(member.Value))
				want = http.StatusConflict
			}
			res := httptest.NewRecorder()
			configured.ServeHTTP(res, req)
			if res.Code != want {
				t.Fatalf("%s from %s got %d, want %d", path, origin, res.Code, want)
			}
		}
	}
	for _, bad := range []string{`{}`, `{"key":""}`, `{"key":1}`, `{"id":1}`, `{"key":"test","text":"forged"}`} {
		request(t, server, remove, bad, admin, 400)
	}

	// A private message and both announcements deliberately share text.
	// An admin who was offline for the live post can still manage it.
	request(t, server, "/api/auth/message", `{"name":"Online","text":"Same"}`, admin, 200)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream := announcementStream(t, ctx, plain, "/api/inbox/events", member)
	var revision int64
	check := func(latest int64, unread int, removed bool) {
		t.Helper()
		var got account.InboxStatus
		if err := stream.Decode(&got); err != nil || got.Latest != latest || got.Unread != unread || !got.Pending {
			t.Fatalf("expected latest %d, unread %d, got %+v (%v)", latest, unread, got, err)
		}
		if got.Revision < revision || (got.Revision > revision) != removed {
			t.Fatalf("unexpected revision change %d to %d (removal %t)", revision, got.Revision, removed)
		}
		revision = got.Revision
	}
	check(1, 1, false)
	public := announcementStream(t, ctx, plain, list+"/events", guest)
	if err := public.Decode(&struct{}{}); err != nil {
		t.Fatal(err)
	}
	request(t, server, publish, `{"text":"Same","includeGuests":true}`, admin, 200)
	check(2, 2, false)
	until := time.Now().Add(time.Minute).UnixMilli()
	request(t, server, publish, fmt.Sprintf(`{"text":"Same","includeGuests":true,"live":true,"deliveryUntil":%d}`, until), admin, 200)
	check(3, 3, false)

	read := func(host *httptest.Server, path string, user *http.Cookie) []account.InboxEntry {
		t.Helper()
		raw, _ := request(t, host, path, "", user, 200)
		var result account.Inbox
		if json.Unmarshal(raw, &result) != nil || result.Entries == nil {
			t.Fatalf("invalid response for %s: %s", path, raw)
		}
		return result.Entries
	}
	posts := read(server, list, admin)
	if len(posts) != 2 || !posts[0].Live || posts[0].DeliveryUntil != until || posts[1].Live ||
		posts[0].AnnouncementKey == posts[1].AnnouncementKey {
		t.Fatalf("unexpected admin list: %+v", posts)
	}
	inbox := read(plain, "/api/inbox", member)
	if len(inbox) != 3 || inbox[2].AnnouncementKey != "" {
		t.Fatalf("unexpected member inbox: %+v", inbox)
	}
	for i := 1; i >= 0; i-- {
		key := posts[i].AnnouncementKey
		var event account.InboxEntry
		if err := public.Decode(&event); err != nil || key == "" || event.AnnouncementKey != key || inbox[i].AnnouncementKey != key {
			t.Fatalf("publication key differs for guests or members: %+v, %+v (%v)", event, inbox[i], err)
		}
	}
	for i, post := range posts {
		payload := fmt.Sprintf(`{"key":%q}`, post.AnnouncementKey)
		request(t, server, remove, payload, admin, 200)
		check(3, 2-i, true)
		var event struct{ Removed string }
		if err := public.Decode(&event); err != nil || event.Removed != post.AnnouncementKey {
			t.Fatalf("guest retraction should contain only the public key: %+v (%v)", event, err)
		}
		raw, _ := request(t, plain, list+"/latest", "", member, 200)
		var lobby struct{ Entry *account.InboxEntry }
		if json.Unmarshal(raw, &lobby) != nil || (lobby.Entry == nil) != (i == 1) ||
			lobby.Entry != nil && lobby.Entry.AnnouncementKey != posts[1].AnnouncementKey {
			t.Fatalf("unexpected lobby after removal: %s", raw)
		}
		raw, _ = request(t, server, remove, payload, admin, 404)
		var failure struct{ Code string }
		if json.Unmarshal(raw, &failure) != nil || failure.Code != "announcement_missing" {
			t.Fatalf("unexpected duplicate delete response: %s", raw)
		}
	}
	if got := read(server, list, admin); len(got) != 0 {
		t.Fatalf("deleted announcements remained in the admin list: %+v", got)
	}
	if got := read(plain, "/api/inbox", member); len(got) != 1 || got[0] != inbox[2] {
		t.Fatalf("private mail was changed: %+v", got)
	}
	late := announcementStream(t, ctx, plain, "/api/inbox/events", offline)
	var status account.InboxStatus
	if err := late.Decode(&status); err != nil || status.Pending || status.Unread != 0 || len(read(plain, "/api/inbox", offline)) != 0 {
		t.Fatalf("deleted notices were delivered to a late member: %+v (%v)", status, err)
	}

	// Deleting a members-only post must not send even its key to guests.
	request(t, server, publish, `{"text":"Members only","live":true}`, admin, 200)
	private := read(server, list, admin)
	if len(private) != 1 || private[0].Text != "Members only" {
		t.Fatalf("wrong members-only list: %+v", private)
	}
	request(t, server, remove, fmt.Sprintf(`{"key":%q}`, private[0].AnnouncementKey), admin, 200)
	request(t, server, publish, `{"text":"Next","includeGuests":true}`, admin, 200)
	var event account.InboxEntry
	if err := public.Decode(&event); err != nil || event.Text != "Next" || event.AnnouncementKey == "" {
		t.Fatalf("unexpected guest event after members-only removal: %+v (%v)", event, err)
	}
}
