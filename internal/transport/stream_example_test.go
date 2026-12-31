//go:build mmsdocs

package transport

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
	"github.com/gorilla/websocket"
)

// Keep the real timers and the same sockets for the entire exercise.
// See docs/operations/connections.md for the timeline and commands.
func TestDocumentedLongConnections(t *testing.T) {
	raw := os.Getenv("MMS_DOC_DURATION")
	if raw == "" {
		t.Skip("set MMS_DOC_DURATION to opt into a real-time connection test")
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration < time.Minute || duration >= 24*time.Hour {
		t.Fatal("MMS_DOC_DURATION must be at least 1m and shorter than the 24h guest session")
	}
	s, host := connectionExampleServer(t)
	_, admin := signup(t, host, "Writer", "temporary-writer", nil)
	_, member := signup(t, host, "Reader", "temporary-reader", nil)
	_, late := signup(t, host, "Later", "temporary-later", nil)
	_, guest := request(t, host, "/api/auth/guest", "{}", nil, 200)
	who, err := s.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	// Announce through a second handler sharing the same database.
	options := s.options
	options.Account.AdminID = who.ID
	writer := New(s.db, options)
	defer writer.Shutdown(t.Context())
	publisher := httptest.NewServer(writer)
	defer publisher.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	fail := make(chan error, 8) // Each of the six readers can report once.
	const announcements = "/api/announcements/events"
	const inbox = "/api/inbox/events"
	const post = "/api/auth/announcement"
	public := watchExampleStream(t, ctx, host, announcements, nil, fail)
	reader := watchExampleStream(t, ctx, host, inbox, member, fail)
	public.expectPost(t, "", 0)
	reader.expectInbox(t, 0)
	seat := watchExampleSeat(t, ctx, host, guest, fail)
	latest := func(c *http.Cookie, want string) {
		t.Helper()
		b, _ := request(t, host, "/api/announcements/latest", "", c, 200)
		var view struct{ Entry *account.InboxEntry }
		if json.Unmarshal(b, &view) != nil || view.Entry == nil || view.Entry.Text != want {
			t.Fatalf("expected lobby post %q, got %s", want, b)
		}
	}
	claim := func() account.Notice {
		t.Helper()
		b, _ := request(t, host, "/api/inbox/claim", "{}", member, 200)
		var n account.Notice
		if err := json.Unmarshal(b, &n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	start := time.Now()
	until := start.Add(2 * duration / 3)
	request(t, publisher, post, `{"text":"Base","includeGuests":true}`, admin, 200)
	public.expectPost(t, "Base", 0)
	reader.expectInbox(t, 1)
	latest(member, "Base")
	window := fmt.Sprintf(`{"text":"Window","live":true,"includeGuests":true,"deliveryUntil":%d}`, until.UnixMilli())
	request(t, publisher, post, window, admin, 200)
	public.expectPost(t, "Window", until.UnixMilli())
	reader.expectInbox(t, 2)
	latest(member, "Window")

	first := claim()
	if first.Entry == nil || first.Entry.Text != "Base" || first.Token == "" {
		t.Fatal("missing first popup lease")
	}
	if busy := claim(); busy.Entry != nil || busy.RetryMS <= 0 || busy.RetryMS > 30000 {
		t.Fatal("second tab was not asked to wait")
	}

	ticker := time.NewTicker(min(10*time.Minute, duration/12))
	defer ticker.Stop()
	// A custom duration may end between checkpoints. Observe the final
	// interval without waiting up to another ten minutes for the ticker.
	finish := time.After(time.Until(start.Add(duration)))
	var renewed, arrived, expired bool
	for {
		select {
		case err := <-fail:
			t.Fatal(err)
		case <-ticker.C:
		case <-finish:
		}
		seat.exchange(t, "ping", "pong")
		request(t, host, "/healthz", "", nil, 200)
		elapsed := time.Since(start)
		t.Logf("%s control pings=%d extra states=%d blank lines public=%d inbox=%d",
			elapsed.Truncate(time.Second), seat.pings.Load(), seat.states.Load(), public.blanks.Load(), reader.blanks.Load())
		if !renewed && elapsed > 31*time.Second {
			again := claim()
			if again.Entry == nil || again.Entry.ID != first.Entry.ID || again.Token == first.Token || again.Token == "" {
				t.Fatal("expected a new lease for the same popup")
			}
			ack := func(token string, status int) {
				t.Helper()
				body := fmt.Sprintf(`{"id":%d,"token":%q}`, first.Entry.ID, token)
				request(t, host, "/api/inbox/ack", body, member, status)
			}
			ack(first.Token, 409)
			ack(again.Token, 200)
			t.Log("reassigned popup and rejected stale acknowledgment")
			renewed = true
		}
		if !arrived && elapsed > duration/3 {
			later := watchExampleStream(t, ctx, host, inbox, late, fail)
			later.expectInbox(t, 2)
			latest(late, "Window")
			visitor := watchExampleStream(t, ctx, host, announcements, guest, fail)
			visitor.expectPost(t, "", 0)
			visitor.expectPost(t, "Window", until.UnixMilli())
			t.Log("late guest and offline member received the active timed post")
			arrived = true
		}
		if !expired && time.Now().After(until.Add(time.Second)) {
			latest(member, "Base")
			latest(late, "Base")
			b, _ := request(t, host, "/api/inbox", "", member, 200)
			var box account.Inbox
			if json.Unmarshal(b, &box) != nil || len(box.Entries) != 2 || box.Entries[0].Text != "Window" ||
				box.Entries[1].Text != "Base" || box.ReadThrough != 0 {
				t.Fatal("both delivered posts should remain unread in the inbox")
			}
			if popup := claim(); popup.Entry != nil {
				t.Fatal("the expired announcement was offered as a popup")
			}
			fresh := watchExampleStream(t, ctx, host, announcements, guest, fail)
			fresh.expectPost(t, "", 0)
			request(t, publisher, post, `{"text":"After","live":true,"includeGuests":true}`, admin, 200)
			fresh.expectPost(t, "After", 0)
			public.expectPost(t, "After", 0)
			reader.expectInbox(t, 3)
			t.Log("confirmed lobby fallback, preserved mail, skipped popup and next live delivery")
			expired = true
		}
		if elapsed >= duration {
			break
		}
	}
	// Leave scheduling slack near timer boundaries. A large shortfall is a failure.
	pingFloor := int64(duration / (22 * time.Second))
	blankFloor := int64(duration / (17 * time.Second))
	if !renewed || !arrived || !expired || seat.pings.Load() < pingFloor ||
		reader.blanks.Load() < blankFloor || public.blanks.Load() < blankFloor {
		t.Fatal("missing timed transition or heartbeat coverage")
	}
	seat.exchange(t, "leave", "left")
	t.Log("explicit leave acknowledged")
}

func connectionExampleServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Log("temporary bbolt database")
		return testServer(t, game.DefaultConfig())
	}
	t.Log("Firestore emulator, isolated project")
	project := fmt.Sprintf("demo-mms-%x", time.Now().UnixNano())
	db, err := storage.OpenFirestore(t.Context(), project, "mms-game")
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, Options{Game: game.DefaultConfig(), Account: identity.Options()})
	server := httptest.NewServer(s)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		server.Close()
		if err := s.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return s, server
}

type exampleStream struct {
	path    string
	records chan []byte
	blanks  atomic.Int64
	fail    <-chan error
}

func watchExampleStream(t *testing.T, ctx context.Context, host *httptest.Server, path string, cookie *http.Cookie, fail chan error) *exampleStream {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", host.URL)
	req.Header.Set(sessionHeader, "none")
	if cookie != nil {
		req.AddCookie(cookie)
		req.Header.Set(sessionHeader, sessionMarker(cookie.Value))
	}
	res, err := host.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/x-ndjson" {
		res.Body.Close()
		t.Fatal(path, res.Status, res.Header.Get("Content-Type"))
	}
	stream := &exampleStream{path: path, records: make(chan []byte, 12), fail: fail}
	go func() {
		defer res.Body.Close()
		lines := bufio.NewScanner(res.Body)
		for lines.Scan() {
			if len(lines.Bytes()) == 0 {
				stream.blanks.Add(1)
				continue
			}
			if !json.Valid(lines.Bytes()) {
				fail <- fmt.Errorf("%s malformed record", path)
				return
			}
			select {
			case stream.records <- bytes.Clone(lines.Bytes()):
			case <-ctx.Done():
				return
			}
		}
		if ctx.Err() == nil {
			fail <- fmt.Errorf("%s unexpected end: %v", path, lines.Err())
		}
	}()
	return stream
}

func (s *exampleStream) next(t *testing.T) []byte {
	t.Helper()
	select {
	case record := <-s.records:
		return record
	case err := <-s.fail:
		t.Fatal(err)
	case <-time.After(8 * time.Second):
		t.Fatalf("%s timed out", s.path)
	}
	return nil
}

func (s *exampleStream) expectPost(t *testing.T, text string, deadline int64) {
	t.Helper()
	raw := s.next(t)
	if text == "" {
		if string(raw) != "{}" {
			t.Fatalf("expected guest readiness, got %s", raw)
		}
		return
	}
	var entry account.InboxEntry
	if json.Unmarshal(raw, &entry) != nil || entry.Text != text || entry.DeliveryUntil != deadline {
		t.Fatalf("expected %q with deadline %d, got %s", text, deadline, raw)
	}
}

func (s *exampleStream) expectInbox(t *testing.T, want int64) {
	t.Helper()
	// A connection can observe intermediate counters during synchronization.
	for {
		raw := s.next(t)
		var status account.InboxStatus
		if json.Unmarshal(raw, &status) != nil || status.AccessChanged || status.Latest > want {
			t.Fatalf("expected inbox at %d, got %s", want, raw)
		}
		if status.Latest == want {
			if int64(status.Unread) != want || status.Pending != (want != 0) {
				t.Fatalf("unexpected unread or pending value: %s", raw)
			}
			return
		}
	}
}

type exampleSeat struct {
	socket        *websocket.Conn
	replies       chan string
	fail          <-chan error
	pings, states atomic.Int64
}

func watchExampleSeat(t *testing.T, ctx context.Context, host *httptest.Server, guest *http.Cookie, fail chan error) *exampleSeat {
	t.Helper()
	c, welcome := join(t, host, guest, "quick", "")
	isWaiting := func(state *game.Snapshot) bool {
		return state != nil && state.RoomID == welcome.RoomID && state.Phase == game.PhaseWaiting &&
			len(state.Players) == 1 && state.Players[0].ID == welcome.PlayerID && state.Players[0].Connected
	}
	if !isWaiting(message(t, c, "state").State) {
		t.Fatal("missing the original waiting seat")
	}
	if err := c.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	seat := &exampleSeat{socket: c, replies: make(chan string, 1), fail: fail}
	pong := c.PingHandler()
	c.SetPingHandler(func(data string) error {
		seat.pings.Add(1)
		return pong(data)
	})
	go func() {
		for {
			var m outgoing
			if err := c.ReadJSON(&m); err != nil {
				if ctx.Err() == nil {
					fail <- fmt.Errorf("seat: %w", err)
				}
				return
			}
			if m.Type == "state" && isWaiting(m.State) {
				seat.states.Add(1)
				continue
			}
			if m.Type != "pong" && m.Type != "left" {
				fail <- fmt.Errorf("unexpected seat update: %s %s", m.Type, m.Code)
				return
			}
			select {
			case seat.replies <- m.Type:
			case <-ctx.Done():
				return
			}
			if m.Type == "left" {
				return
			}
		}
	}()
	return seat
}

func (s *exampleSeat) exchange(t *testing.T, kind, want string) {
	t.Helper()
	send(t, s.socket, fmt.Sprintf(`{"type":%q}`, kind))
	select {
	case reply := <-s.replies:
		if reply != want {
			t.Fatalf("expected %s, got %s", want, reply)
		}
	case err := <-s.fail:
		t.Fatal(err)
	case <-time.After(8 * time.Second):
		t.Fatalf("timed out waiting for %s", want)
	}
}
