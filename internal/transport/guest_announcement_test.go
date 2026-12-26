package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

func TestActiveGuestAnnouncements(t *testing.T) {
	s, visitors := testServer(t, game.DefaultConfig())
	_, admin := signup(t, visitors, "Sender", "1234567890", nil)
	_, member := signup(t, visitors, "Player", "1234567890", nil)
	_, guest := request(t, visitors, "/api/auth/guest", `{"name":"Player"}`, nil, 200)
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

	const path = "/api/auth/announcement"
	const public = `{"text":"Welcome!","includeGuests":true}`
	request(t, server, path, public, nil, 401)
	request(t, server, path, public, member, 403)
	request(t, server, path, public, guest, 403)
	request(t, server, "/api/auth/message", `{"name":"Player","text":"Private","includeGuests":true}`, admin, 400)
	request(t, server, path, `{"text":"Past","includeGuests":true}`, admin, 200)
	request(t, visitors, "/api/inbox", "", guest, 401)

	// Subscribe through another instance. Neither connection gets a backlog.
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	connect := func(cookie *http.Cookie, marker string, want int) *json.Decoder {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, "GET", visitors.URL+"/api/announcements/events", nil)
		if marker != "" {
			req.Header.Set(sessionHeader, marker)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := visitors.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		if res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("guest stream returned %s, cache control %q", res.Status, res.Header.Get("Cache-Control"))
		}
		if want != 200 {
			return nil
		}
		stream := json.NewDecoder(res.Body)
		stream.DisallowUnknownFields()
		if err := stream.Decode(&struct{}{}); err != nil {
			t.Fatalf("expected an empty ready event: %v", err)
		}
		return stream
	}
	connect(nil, "", 403)
	connect(guest, sessionMarker(""), 409)
	anonymous := connect(nil, sessionMarker(""), 200)
	named := connect(guest, sessionMarker(guest.Value), 200)
	request(t, server, "/api/auth/message", `{"name":"Player","text":"Private"}`, admin, 200)
	request(t, server, path, `{"text":"Members"}`, admin, 200)
	request(t, server, path, `{"text":"Also members","includeGuests":false}`, admin, 200)
	request(t, server, path, public, admin, 200)
	check := func(stream *json.Decoder, text string) {
		t.Helper()
		var entry account.InboxEntry
		if err := stream.Decode(&entry); err != nil || !entry.Announcement || entry.ID <= 0 ||
			entry.CreatedAt <= 0 || entry.Text != text || entry.Item != "" || entry.IncludeGuests {
			t.Fatalf("unexpected guest event: %+v (%v)", entry, err)
		}
	}
	check(anonymous, "Welcome!")
	check(named, "Welcome!")
	late := connect(nil, sessionMarker(""), 200)
	request(t, server, path, `{"text":"Next","includeGuests":true}`, admin, 200)
	for _, stream := range []*json.Decoder{anonymous, named, late} {
		check(stream, "Next")
	}

	body, _ := request(t, visitors, "/api/inbox", "", member, 200)
	var inbox account.Inbox
	if err := json.Unmarshal(body, &inbox); err != nil || len(inbox.Entries) != 6 {
		t.Fatalf("member inbox: %s (%v)", body, err)
	}
	for i, text := range []string{"Next", "Welcome!", "Also members", "Members", "Private", "Past"} {
		if entry := inbox.Entries[i]; entry.Text != text || entry.Announcement != (text != "Private") || entry.IncludeGuests {
			t.Fatalf("member entry %d: %+v", i, entry)
		}
	}
}
