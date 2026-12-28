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

func announcementStream(t *testing.T, ctx context.Context, host *httptest.Server, path string, cookie *http.Cookie) *json.Decoder {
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
	a, b := announcementStream(t, ctx, plain, events, online), announcementStream(t, ctx, server, events, online)
	checkStatus(a, account.InboxStatus{})
	checkStatus(b, account.InboxStatus{})
	public := announcementStream(t, ctx, plain, "/api/announcements/events", guest)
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
	late := announcementStream(t, ctx, plain, events, offline)
	checkStatus(late, account.InboxStatus{Latest: 1, Unread: 1, Pending: true})
	checkLatest(offline, "Scheduled maintenance", false)
	if notice := claim(offline); notice.Entry == nil || notice.Entry.Live || notice.Entry.Text != "Scheduled maintenance" {
		t.Fatalf("unexpected offline notice: %+v", notice)
	}
}

func TestLiveAnnouncementDeadline(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Sender", "1234567890", nil)
	_, member := signup(t, plain, "Late", "1234567890", nil)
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
	until := time.Now().Add(time.Minute).UnixMilli()
	request(t, server, post, fmt.Sprintf(`{"text":"Regular","deliveryUntil":%d}`, until), admin, 400)
	request(t, server, "/api/auth/message", fmt.Sprintf(`{"name":"Late","text":"Private","deliveryUntil":%d}`, until), admin, 400)
	for _, invalid := range []string{"null", "0", "-1", "1", "1.5", `"tomorrow"`, "8640000000000001"} {
		raw, _ := request(t, server, post, fmt.Sprintf(`{"text":"Invalid","live":true,"deliveryUntil":%s}`, invalid), admin, 400)
		var result struct{ Code string }
		if json.Unmarshal(raw, &result) != nil || result.Code != "announcement_deadline" {
			t.Fatalf("deadline %s: %s", invalid, raw)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	timed := fmt.Sprintf(`{"text":"Members","live":true,"deliveryUntil":%d}`, until)
	request(t, server, post, timed, member, 403)
	request(t, server, post, timed, admin, 200)
	late := announcementStream(t, ctx, plain, "/api/inbox/events", member)
	var status account.InboxStatus
	if err := late.Decode(&status); err != nil || status.Latest != 1 || !status.Pending {
		t.Fatalf("late member: %+v, %v", status, err)
	}
	body, _ := request(t, plain, "/api/inbox", "", member, 200)
	var box account.Inbox
	if json.Unmarshal(body, &box) != nil || len(box.Entries) != 1 || box.Entries[0].DeliveryUntil != until {
		t.Fatalf("missing member deadline: %s", body)
	}

	request(t, server, post, `{"text":"Already over","live":true,"includeGuests":true}`, admin, 200)
	request(t, server, post, `{"text":"Regular","includeGuests":true}`, admin, 200)
	// The active window can be larger than the stream's 16-slot queue.
	for i := range 18 {
		request(t, server, post, fmt.Sprintf(`{"text":"Post %d","live":true,"includeGuests":true,"deliveryUntil":%d}`, i, until), admin, 200)
	}
	check := func(stream *json.Decoder, text string, deadline int64) {
		t.Helper()
		var entry account.InboxEntry
		if err := stream.Decode(&entry); err != nil || !entry.Announcement || !entry.Live ||
			entry.Text != text || entry.DeliveryUntil != deadline || entry.IncludeGuests {
			t.Fatalf("expected %q, got %+v, err %v", text, entry, err)
		}
	}
	connect := func() *json.Decoder {
		t.Helper()
		stream := announcementStream(t, ctx, plain, "/api/announcements/events", guest)
		if err := stream.Decode(&struct{}{}); err != nil {
			t.Fatal(err)
		}
		for i := range 18 {
			check(stream, fmt.Sprintf("Post %d", i), until)
		}
		return stream
	}
	cold, warm := connect(), connect()
	// Let a public post expire without publishing another snapshot. A new
	// connection must filter the stale entry out of the shared cache.
	short := time.Now().Add(time.Second).UnixMilli()
	request(t, server, post, fmt.Sprintf(`{"text":"Brief","live":true,"includeGuests":true,"deliveryUntil":%d}`, short), admin, 200)
	check(cold, "Brief", short)
	check(warm, "Brief", short)
	time.Sleep(time.Until(time.UnixMilli(short)))
	after := connect()
	request(t, server, post, `{"text":"Next","live":true,"includeGuests":true}`, admin, 200)
	for _, stream := range []*json.Decoder{cold, warm, after} {
		check(stream, "Next", 0)
	}
}
