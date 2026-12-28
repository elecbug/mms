package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

func TestLiveAnnouncementDelivery(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Sender", "1234567890", nil)
	_, online := signup(t, plain, "Online", "1234567890", nil)
	_, offline := signup(t, plain, "Offline", "1234567890", nil)
	_, guest := request(t, plain, "/api/auth/guest", "{}", nil, 200)
	session, err := s.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	opts := s.options
	opts.Account.AdminID = session.ID
	publisher := New(s.db, opts)
	defer publisher.Shutdown(t.Context())
	server := httptest.NewServer(publisher)
	defer server.Close()

	const post = "/api/auth/announcement"
	const latest = "/api/announcements/latest"
	const live = `{"text":"Members here","live":true}`
	request(t, server, post, live, nil, 401)
	request(t, server, post, live, online, 403)
	request(t, server, post, live, guest, 403)
	request(t, server, "/api/auth/message", `{"name":"Online","text":"Private","live":true}`, admin, 400)
	request(t, plain, latest, "", nil, 401)
	request(t, plain, latest, "", guest, 401)

	checkLatest := func(cookie *http.Cookie, text string, live bool) {
		t.Helper()
		raw, _ := request(t, plain, latest, "", cookie, 200)
		var result map[string]*account.InboxEntry
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		entry, ok := result["entry"]
		if !ok || len(result) != 1 || (entry == nil) != (text == "") ||
			entry != nil && (!entry.Announcement || entry.Text != text || entry.Live != live || entry.IncludeGuests) {
			t.Fatalf("expected latest announcement %q (live %t), got %s", text, live, raw)
		}
	}
	claim := func(cookie *http.Cookie) account.Notice {
		t.Helper()
		raw, _ := request(t, plain, "/api/inbox/claim", "{}", cookie, 200)
		var n account.Notice
		if err := json.Unmarshal(raw, &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	connect := func(host *httptest.Server, path string, cookie *http.Cookie) *json.Decoder {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, "GET", host.URL+path, nil)
		req.AddCookie(cookie)
		req.Header.Set(sessionHeader, sessionMarker(cookie.Value))
		res, err := host.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		if res.StatusCode != 200 {
			t.Fatalf("%s returned %s", path, res.Status)
		}
		d := json.NewDecoder(res.Body)
		d.DisallowUnknownFields()
		return d
	}
	checkStatus := func(stream *json.Decoder, want account.InboxStatus) {
		t.Helper()
		var got account.InboxStatus
		if err := stream.Decode(&got); err != nil || got != want {
			t.Fatalf("inbox stream got %+v, want %+v, err %v", got, want, err)
		}
	}

	// The same account is connected to two instances. The first status
	// establishes that both subscriptions are ready before publication.
	const events = "/api/inbox/events"
	a, b := connect(plain, events, online), connect(server, events, online)
	checkStatus(a, account.InboxStatus{})
	checkStatus(b, account.InboxStatus{})
	public := connect(plain, "/api/announcements/events", guest)
	if err := public.Decode(&struct{}{}); err != nil {
		t.Fatal(err)
	}
	request(t, server, post, live, admin, 200)
	for _, stream := range []*json.Decoder{a, b} {
		checkStatus(stream, account.InboxStatus{Latest: 1, Unread: 1, Pending: true})
	}
	checkLatest(online, "Members here", true)
	checkLatest(offline, "", false)
	n := claim(online)
	if n.Entry == nil || !n.Entry.Announcement || !n.Entry.Live || n.Entry.Text != "Members here" || n.Token == "" {
		t.Fatalf("unexpected live notice: %+v", n)
	}
	if other := claim(online); other.Entry != nil || other.Token != "" {
		t.Fatal("second tab claimed a live notice twice")
	}
	request(t, server, "/api/inbox/ack", fmt.Sprintf(`{"id":1,"token":%q}`, n.Token), online, 200)
	checkStatus(a, account.InboxStatus{Latest: 1, Unread: 1})
	if claim(online).Entry != nil {
		t.Fatal("acknowledged live notice was replayed")
	}

	request(t, server, post, `{"text":"Scheduled maintenance"}`, admin, 200)
	checkStatus(a, account.InboxStatus{Latest: 2, Unread: 2, Pending: true})
	request(t, server, post, `{"text":"Everyone here","live":true,"includeGuests":true}`, admin, 200)
	checkStatus(a, account.InboxStatus{Latest: 3, Unread: 3, Pending: true})
	var entry account.InboxEntry
	if err := public.Decode(&entry); err != nil || !entry.Announcement || !entry.Live ||
		entry.Text != "Everyone here" || entry.IncludeGuests {
		t.Fatalf("unexpected public event: %+v, err %v", entry, err)
	}
	request(t, server, "/api/auth/message", `{"name":"Online","text":"Private"}`, admin, 200)
	checkLatest(online, "Everyone here", true)
	raw, _ := request(t, server, "/api/inbox", "", online, 200)
	var box account.Inbox
	if err := json.Unmarshal(raw, &box); err != nil || len(box.Entries) != 4 || box.ReadThrough != 0 ||
		box.Entries[0].Announcement || box.Entries[0].Text != "Private" || !box.Entries[1].Live ||
		box.Entries[2].Live || box.Entries[3] != *n.Entry {
		t.Fatalf("unexpected history across tabs: %s", raw)
	}

	// Valid session cookies and ordinary API reads alone are not subscriptions.
	// A late stream imports just the default announcement, with no live replay.
	checkLatest(admin, "Scheduled maintenance", false)
	late := connect(plain, events, offline)
	checkStatus(late, account.InboxStatus{Latest: 1, Unread: 1, Pending: true})
	checkLatest(offline, "Scheduled maintenance", false)
	if notice := claim(offline); notice.Entry == nil || notice.Entry.Live || notice.Entry.Text != "Scheduled maintenance" {
		t.Fatalf("unexpected offline notice: %+v", notice)
	}
}
