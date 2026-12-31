package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type observedNotifications struct {
	LobbyPost string               `json:"-"`
	Cursor    string               `json:"cursor"`
	Inbox     *account.InboxStatus `json:"inbox"`
	Events    []json.RawMessage    `json:"events"`
	Changed   *bool                `json:"accessChanged"`
}

func notify(t *testing.T, handler http.Handler, cookie *http.Cookie, in notificationRequest, want int) observedNotifications {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "https://example.org/api/notifications", bytes.NewReader(body))
	req.Header.Set("Origin", "https://example.org")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(sessionHeader, "none")
	if cookie != nil {
		req.AddCookie(cookie)
		req.Header.Set(sessionHeader, sessionMarker(cookie.Value))
	}
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, req)
	if out.Code != want || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("notification code=%d want %d, cache=%s", out.Code, want, out.Header().Get("Cache-Control"))
	}
	var reply observedNotifications
	if want == 200 {
		reply.LobbyPost = out.Header().Get("X-MMS-Lobby-Post")
		d := json.NewDecoder(out.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(&reply); err != nil || out.Flushed || out.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatal("expected one finite JSON response", err)
		}
		if reply.LobbyPost != "" && (reply.Inbox == nil || in.View != "member" || reply.Inbox.Latest == 0) {
			t.Fatal("lobby post hint without a member inbox")
		}
		if reply.Changed != nil {
			if reply.Cursor != "" || reply.Inbox != nil || reply.Events != nil {
				t.Fatal("access signal contained notification data")
			}
		} else if len(reply.Cursor) != 64 || (reply.Inbox != nil) != (in.View == "member") || reply.Inbox != nil && reply.Events != nil {
			t.Fatal("unexpected audience in response")
		}
	}
	return reply
}

type notificationDB struct {
	storage.DB
	transactions, batches, singles, reads, watches, stats atomic.Int64
}

func (d *notificationDB) Get(ctx context.Context, key string, value any) (bool, error) {
	d.singles.Add(1)
	d.reads.Add(1)
	if strings.HasPrefix(key, "mms_stats/") {
		d.stats.Add(1)
	}
	return d.DB.Get(ctx, key, value)
}

func (d *notificationDB) Run(ctx context.Context, f func(storage.Tx) error) error {
	d.transactions.Add(1)
	return d.DB.Run(ctx, f)
}
func (d *notificationDB) GetAll(ctx context.Context, v map[string]any) error {
	d.batches.Add(1)
	d.reads.Add(int64(len(v)))
	for key := range v {
		if strings.HasPrefix(key, "mms_stats/") {
			d.stats.Add(1)
		}
	}
	return d.DB.GetAll(ctx, v)
}
func (d *notificationDB) Watch(ctx context.Context, path string, f func([]byte) error) error {
	d.watches.Add(1)
	return d.DB.Watch(ctx, path, f)
}

type interruptedLookup struct {
	storage.DB
	disconnect context.CancelFunc
	err        error
}

func (d interruptedLookup) Get(context.Context, string, any) (bool, error) {
	if d.disconnect != nil {
		d.disconnect()
	}
	return false, d.err
}

func TestNotificationCancellation(t *testing.T) {
	rpcCanceled := fmt.Errorf("read: %w", status.Error(codes.Canceled, "context canceled"))
	for _, tc := range []struct {
		name         string
		err          error
		disconnected bool
		silent       bool
	}{
		{"browser closed", context.Canceled, true, true},
		{"browser closed during RPC", rpcCanceled, true, true},
		{"storage canceled", rpcCanceled, false, false},
		{"operation canceled", context.Canceled, false, false},
		{"deadline", context.DeadlineExceeded, true, false},
		{"storage unavailable", status.Error(codes.Unavailable, "offline"), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			db := interruptedLookup{err: tc.err}
			if tc.disconnected {
				db.disconnect = cancel
			}
			s := New(db, Options{Game: game.DefaultConfig(), Account: identity.Options()})
			defer s.Shutdown(t.Context())
			token := strings.Repeat("a", 43)
			r := httptest.NewRequestWithContext(ctx, "POST", "https://example.org/api/notifications", strings.NewReader(`{"view":"member"}`))
			r.Header.Set("Origin", "https://example.org")
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set(sessionHeader, sessionMarker(token))
			r.AddCookie(&http.Cookie{Name: s.cookieName("session"), Value: token})
			out := httptest.NewRecorder()
			s.ServeHTTP(out, r)
			if tc.silent {
				if ctx.Err() != context.Canceled || out.Body.Len() != 0 || out.Header().Get("Content-Type") != "" {
					t.Fatal("interrupted poll produced a response")
				}
			} else if out.Code != http.StatusServiceUnavailable || !strings.Contains(out.Body.String(), `"code":"server"`) {
				t.Fatalf("unexpected response to storage failure: %d %s", out.Code, out.Body)
			}
		})
	}
}

func TestNotificationSnapshots(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var raw storage.DB
			var err error
			if backend == "file" {
				raw, err = storage.OpenFile(filepath.Join(t.TempDir(), "mail.db"))
			} else {
				if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
					t.Skip("requires Firestore emulator")
				}
				raw, err = storage.OpenFirestore(t.Context(), fmt.Sprintf("demo-mms-%x", time.Now().UnixNano()), "mms-game")
			}
			if err != nil {
				t.Fatal(err)
			}
			defer raw.Close()
			db := &notificationDB{DB: raw}
			options := Options{Game: game.DefaultConfig(), Account: identity.Options(), CloudRun: true}
			a := New(db, options)
			defer a.Shutdown(t.Context())
			host := httptest.NewServer(a)
			defer host.Close()
			_, admin := signup(t, host, "Writer", "writer-pass", nil)
			_, reader := signup(t, host, "Reader", "reader-pass", nil)
			_, late := signup(t, host, "Later", "later-pass", nil)
			_, guest := request(t, host, "/api/auth/guest", "{}", nil, 200)
			who, err := a.accounts.Session(t.Context(), admin.Value)
			if err != nil {
				t.Fatal(err)
			}
			options.Account.AdminID = who.ID
			b := New(db, options)
			defer b.Shutdown(t.Context())
			editor := httptest.NewServer(b)
			defer editor.Close()
			post := func(text string) { request(t, editor, "/api/auth/announcement", text, admin, 200) }

			member := notificationRequest{View: "member", Restrictions: "0:0"}
			public := notificationRequest{View: "visitor", Restrictions: "0:0"}
			named := notificationRequest{View: "guest", Restrictions: "0:0"}
			check := func(s *Server, c *http.Cookie, input *notificationRequest) observedNotifications {
				t.Helper()
				got := notify(t, s, c, *input, 200)
				if got.Changed != nil {
					t.Fatal("unexpected access reset")
				}
				input.Cursor = got.Cursor
				return got
			}
			post(`{"text":"Past","live":true,"includeGuests":true}`)
			if check(a, reader, &member).Inbox.Latest != 0 || check(a, nil, &public).Events != nil || check(b, guest, &named).Events != nil {
				t.Fatal("past live announcement replayed")
			}
			// A different instance must discover the keys itself without writing.
			writes := db.transactions.Load()
			check(b, reader, &member)
			check(a, guest, &named)
			batches, singles := db.batches.Load(), db.singles.Load()
			reads, stats := db.reads.Load(), db.stats.Load()
			for range 4 {
				check(b, reader, &member)
				check(a, guest, &named)
				check(b, nil, &public)
			}
			t.Logf("12 quiet refreshes: %d single reads + %d batches, %d documents", db.singles.Load()-singles, db.batches.Load()-batches, db.reads.Load()-reads)
			if db.transactions.Load() != writes || db.batches.Load() != batches+8 || db.singles.Load() != singles+4 || db.watches.Load() != 0 {
				t.Fatal("idle check opened a watch, wrote shared state or missed a batch")
			}
			// One call per check. Member 5 documents, guest 2, visitor 1.
			if db.reads.Load()-reads != 4*(5+2+1) || db.stats.Load() != stats {
				t.Fatal("unexpected document reads on quiet checks")
			}
			// A notification lookup already located the member's credential.
			// Reuse the paths, checking both documents on every call.
			batches, reads = db.batches.Load(), db.reads.Load()
			for _, load := range []func(context.Context, string) (account.Session, error){
				b.accounts.SessionStatus, b.accounts.LobbyAccess, b.accounts.Session,
			} {
				if current, err := load(t.Context(), reader.Value); err != nil || current.Name != "Reader" {
					t.Fatal("wrong member after a notification check", err)
				}
			}
			if db.batches.Load()-batches != 3 || db.reads.Load()-reads != 6 || db.transactions.Load() != writes {
				t.Fatal("expected three independent two-document session checks")
			}
			otherTab := member
			post(`{"text":"Active","includeGuests":true,"live":true}`)
			post(`{"text":"Members only","live":true}`)
			request(t, editor, "/api/auth/message", `{"name":"Reader","text":"Private"}`, admin, 200)
			// An old cursor supplied by another account cannot import the live backlog.
			foreign := member
			if check(b, late, &foreign).Inbox.Latest != 0 {
				t.Fatal("cursor crossed account boundary")
			}
			guestCopy := public
			guestCopy.View = "guest"
			if check(b, guest, &guestCopy).Events != nil {
				t.Fatal("cursor crossed a login boundary")
			}
			for _, reply := range []observedNotifications{check(b, nil, &public), check(a, guest, &named)} {
				if len(reply.Events) != 1 {
					t.Fatal("wrong number of public posts")
				}
				var got account.InboxEntry
				if err := json.Unmarshal(reply.Events[0], &got); err != nil || got.Text != "Active" || got.IncludeGuests || !got.Live {
					t.Fatal("unexpected guest projection", err)
				}
			}
			if check(a, nil, &public).Events != nil {
				t.Fatal("same public post arrived twice")
			}
			for _, reply := range []observedNotifications{check(b, reader, &member), check(a, reader, &otherTab)} {
				if reply.LobbyPost != "3" || *reply.Inbox != (account.InboxStatus{Latest: 3, Unread: 3, Pending: true}) {
					t.Fatal("unexpected counters", reply.Inbox)
				}
			}
			post(`{"text":"Standard","includeGuests":true}`)
			until := time.Now().Add(time.Minute).UnixMilli()
			post(fmt.Sprintf(`{"text":"Deadline","includeGuests":true,"live":true,"deliveryUntil":%d}`, until))
			if len(check(a, nil, &public).Events) != 2 {
				t.Fatal("missed public posts")
			}
			visiting := notificationRequest{View: "visitor", Restrictions: "0:0"}
			if posts := check(b, nil, &visiting).Events; len(posts) != 1 || !bytes.Contains(posts[0], []byte("Deadline")) {
				t.Fatal("wrong timed delivery on entry")
			}
			arriving := notificationRequest{View: "member", Restrictions: "0:0"}
			fresh, returning := check(a, late, &arriving), check(b, reader, &member)
			if fresh.Inbox.Latest != 2 || fresh.LobbyPost != "2" || returning.Inbox.Latest != 5 || returning.LobbyPost != "5" {
				t.Fatal("incorrect new and returning member histories")
			}
			request(t, editor, "/api/announcements/delete", `{"key":"5"}`, admin, 200)
			if posts := check(a, nil, &public).Events; len(posts) != 1 || string(posts[0]) != `{"removed":"5"}` {
				t.Fatal("missing public withdrawal")
			}
			fallback := check(a, reader, &member)
			if status := fallback.Inbox; fallback.LobbyPost != "4" || status.Revision == 0 || status.Latest != 5 || status.Unread != 4 {
				t.Fatal("missing inbox withdrawal", status)
			}
			request(t, host, "/api/auth/logout", "{}", reader, 200)
			notify(t, b, reader, member, 401)
			check(a, reader, &visiting) // session discovery treats the stale cookie as a visitor
		})
	}
}

func TestNotificationCursor(t *testing.T) {
	key := make(cursorKey, 32)
	now := time.Now()
	const scope = "member/example"
	c := key.issue(scope, 123, now)
	if value := key.verify(scope, c, now.Add(cursorLifetime-time.Millisecond)); value == nil || *value != 123 {
		t.Fatal("failed to restore live baseline")
	}
	if key.verify(scope, c, now.Add(cursorLifetime)) != nil || key.verify("guest/example", c, now) != nil {
		t.Fatal("accepted expired or unrelated cursor")
	}
	for _, v := range []string{"", "123", c[1:], strings.Repeat("!", 64), strings.Repeat("A", 64), c[:20] + "!!" + c[22:]} {
		if key.verify(scope, v, now) != nil {
			t.Fatal("expected a new visit")
		}
	}
}

func TestCloudRunLegacyStreamBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Server{options: Options{CloudRun: true}}
		ctx, cancel := s.eventContext(t.Context())
		defer cancel()
		out := httptest.NewRecorder()
		start := time.Now()
		streamEvents(ctx, out, make(chan bool), func(*json.Encoder, bool) error { return nil })
		if elapsed := time.Since(start); elapsed != 30*time.Second {
			t.Fatalf("legacy stream lifetime %v without a disconnect signal", elapsed)
		}
		if !out.Flushed || out.Body.Len() < 1 || out.Body.Len() > 2 || strings.TrimSpace(out.Body.String()) != "" {
			t.Fatal("missing legacy heartbeat")
		}
	})
}

func TestNotificationSessionMarkers(t *testing.T) {
	s, h := testServer(t, game.DefaultConfig())
	_, guest := request(t, h, "/api/auth/guest", "{}", nil, 200)
	for _, tt := range []struct {
		origin, marker, body string
		want                 int
	}{
		{"https://other.example", "none", "{}", 403},
		{"https://example.org", "", "{}", 403},
		{"https://example.org", "none", "{}", 409},
		{"https://example.org", sessionMarker(guest.Value), `{"view":"other"}`, 400},
		{"https://example.org", sessionMarker(guest.Value), `{"view":"guest","start":0}`, 400},
	} {
		req := httptest.NewRequest("POST", "https://example.org/api/notifications", strings.NewReader(tt.body))
		req.AddCookie(guest)
		req.Header.Set("Origin", tt.origin)
		req.Header.Set(sessionHeader, tt.marker)
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		s.ServeHTTP(out, req)
		if out.Code != tt.want {
			t.Fatalf("got %d want %d", out.Code, tt.want)
		}
	}
	for _, view := range []string{"locked", "member", "visitor"} {
		reply := notify(t, s, guest, notificationRequest{View: view, Restrictions: "0:0"}, 200)
		if reply.Changed == nil || !*reply.Changed {
			t.Fatal("expected access change without personal data")
		}
	}
}

func TestLobbyAccessAvoidsEquipmentReads(t *testing.T) {
	base, server := testServer(t, game.DefaultConfig())
	_, admin := signup(t, server, "Giver", "temporary-giver", nil)
	_, player := signup(t, server, "Reader", "temporary-reader", nil)
	owner, err := base.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	opts := base.options
	opts.Account.AdminID = owner.ID
	db := &notificationDB{DB: base.db}
	handler := New(db, opts)
	defer handler.Shutdown(t.Context())
	host := httptest.NewServer(handler)
	defer host.Close()
	request(t, host, "/api/auth/gift", `{"name":"Reader","item":"head:trophy"}`, admin, 200)
	input := notificationRequest{View: "member", Restrictions: "0:0"}
	gift := notify(t, handler, player, input, 200)
	if gift.LobbyPost != "0" || !gift.Inbox.Pending || gift.Inbox.LastGift != 1 {
		t.Fatal("a gift was treated as a lobby post")
	}
	body, _ := request(t, host, "/api/inbox/claim", "{}", player, 200)
	var notice account.Notice
	if err := json.Unmarshal(body, &notice); err != nil || notice.Entry == nil || notice.Token == "" {
		t.Fatal("missing gift", err)
	}
	request(t, host, "/api/inbox/ack", fmt.Sprintf(`{"id":1,"token":%q}`, notice.Token), player, 200)
	input.Cursor = gift.Cursor
	if quiet := notify(t, handler, player, input, 200); quiet.Inbox.Pending || quiet.LobbyPost != "" {
		t.Fatal("quiet refresh sent an unnecessary hint")
	}
	input.Cursor = ""
	if notify(t, handler, player, input, 200).LobbyPost != "0" {
		t.Fatal("returning reader missed an empty lobby")
	}
	request(t, host, "/api/auth/avatar", `{"avatar":{"head":"trophy"}}`, player, 200)
	check := func(path string, reads int64) []byte {
		t.Helper()
		before := db.stats.Load()
		body, _ := request(t, host, path, "", player, 200)
		if n := db.stats.Load() - before; n != reads {
			t.Fatalf("%s read stats %d times, want %d", path, n, reads)
		}
		return body
	}
	beforeReads, beforeBatches, beforeSingles := db.reads.Load(), db.batches.Load(), db.singles.Load()
	check("/api/profile", 1)
	if db.reads.Load()-beforeReads != 3 || db.batches.Load()-beforeBatches != 1 || db.singles.Load() != beforeSingles {
		t.Fatal("a warm profile should batch the session, owner and statistics")
	}
	check("/api/inbox", 0)
	if !bytes.Contains(check("/api/auth/session", 1), []byte(`"head":"trophy"`)) {
		t.Fatal("visible outfit was lost")
	}
	session, err := handler.accounts.LobbyAccess(t.Context(), player.Value)
	if err != nil || session.Avatar != (account.Avatar{}) {
		t.Fatal("unchecked avatar returned by an access check")
	}
	room, err := handler.accounts.Session(t.Context(), player.Value)
	if err != nil || room.Avatar.Head != "trophy" {
		t.Fatal("game admission lost the verified outfit")
	}
	request(t, host, "/api/auth/logout", "{}", player, 200)
	request(t, host, "/api/profile", "", player, 401)
}
