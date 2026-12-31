package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

func TestOnline(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	const path = "/api/presence"
	get := httptest.NewRecorder()
	s.ServeHTTP(get, httptest.NewRequest(http.MethodGet, path, nil))
	if get.Code < 400 || len(get.Result().Cookies()) != 0 {
		t.Fatal("GET counted as a visit")
	}
	other := httptest.NewRequest(http.MethodPost, path, nil)
	other.Header.Set("Origin", "https://other.example")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, other)
	if rec.Code != 403 || len(rec.Result().Cookies()) != 0 {
		t.Fatal("cross-origin heartbeat accepted")
	}

	body, cookie := request(t, server, path, "{}", nil, 200)
	if cookie == nil || cookie.Name != "mms_presence" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Expires.After(time.Now().Add(onlineWindow)) || cookie.Expires.Before(time.Now().Add(onlineWindow-5*time.Second)) {
		t.Fatal("expected a temporary, host-only cookie")
	}
	if strings.TrimSpace(string(body)) != `{"online":1}` {
		t.Fatalf("unexpected public data: %s", body)
	}
	body, again := request(t, server, path, "{}", cookie, 200)
	if again == nil || cookie.Value != again.Value || strings.TrimSpace(string(body)) != `{"online":1}` {
		t.Fatal("counted a second tab")
	}
	body, second := request(t, server, path, "{}", nil, 200)
	if second == nil || cookie.Value == second.Value || strings.TrimSpace(string(body)) != `{"online":2}` {
		t.Fatal("second browser didn't join")
	}
	var stored map[string]int64
	if found, err := s.db.Get(t.Context(), onlineKey, &stored); err != nil || !found || len(stored) != 1 || stored[cookie.Value] != 0 {
		t.Fatal("expected one batched update with no raw cookie")
	}
}

func TestOnlineMergesInstancesAndExpires(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	now := time.Now().Truncate(time.Second)
	var a, b presence
	observe := func(instance *presence, id string, elapsed time.Duration, want int) {
		t.Helper()
		count, err := instance.visit(t.Context(), s.db, id, now.Add(elapsed))
		if err != nil || count != want {
			t.Fatalf("count at %s got %d, %v, want %d", elapsed, count, err, want)
		}
	}
	observe(&a, "one", 0, 1)
	observe(&b, "one", time.Second, 1)
	observe(&b, "two", 2*time.Second, 2)
	observe(&b, "two", 12*time.Second, 2)
	observe(&a, "three", 13*time.Second, 3)
	observe(&a, "one", 40*time.Second, 3)
	// A stale cache must not overwrite a newer visit on the other instance.
	observe(&b, "two", 70*time.Second, 3)
	observe(&b, "two", onlineWindow+13*time.Second, 2)
	observe(&a, "two", onlineWindow+40*time.Second, 1)
}

func TestOnlineAfterFullCacheExpires(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	now := time.Now().Truncate(time.Second)
	p := presence{seen: make(map[string]int64, onlineLimit)}
	for i := range onlineLimit {
		p.seen[strconv.Itoa(i)] = now.Add(-onlineWindow).Unix()
	}
	count, err := p.visit(t.Context(), s.db, "current", now)
	if err != nil || count != 1 || p.seen["current"] != now.Unix() {
		t.Fatalf("missed the first returning visitor after inactivity: count=%d err=%v", count, err)
	}
}

type interruptedVisit struct {
	storage.DB
	cancel context.CancelFunc
}

func (db interruptedVisit) Run(ctx context.Context, _ func(storage.Tx) error) error {
	if db.cancel != nil {
		db.cancel()
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestOnlineCanceledWaiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var p presence
		first, release := context.WithCancel(t.Context())
		defer release()
		go p.visit(first, interruptedVisit{}, "first", time.Now())
		synctest.Wait()
		next, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			_, err := p.visit(next, interruptedVisit{}, "next", time.Now())
			done <- err
		}()
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			if err != context.Canceled {
				t.Fatal(err)
			}
		default:
			t.Fatal("canceled visit blocked on another tab's merge")
		}
	})
}

func TestOnlineInterruptedSync(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	var p presence
	now := time.Now().Truncate(time.Second)
	cancelVisit := func(key string, when time.Time) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if _, err := p.visit(ctx, interruptedVisit{s.db, cancel}, key, when); err != context.Canceled {
			t.Fatal("expected an interrupted presence merge", err)
		}
	}
	cancelVisit("gone", now)
	when := now.Add(time.Second)
	if n, err := p.visit(t.Context(), s.db, "here", when); err != nil || n != 1 {
		t.Fatal("a canceled request affected the next visitor", n, err)
	}
	cancelVisit("here", when.Add(onlineSync))
	if p.seen["here"] != when.Unix() {
		t.Fatal("an interrupted update extended a visit")
	}
	if n, err := p.visit(t.Context(), s.db, "other", when.Add(onlineWindow)); err != nil || n != 1 {
		t.Fatal("unexpected previous visitor", n, err)
	}
}

func TestOnlineSkipsIdenticalMerge(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	now := time.Now().Truncate(time.Second)
	for i := range 2 {
		var instance presence
		when := now.Add(time.Duration(i) * 500 * time.Millisecond)
		if n, err := instance.visit(t.Context(), s.db, "shared", when); err != nil || n != 1 {
			t.Fatal("unexpected visit", n, err)
		}
	}
	if err := s.db.Run(t.Context(), func(tx storage.Tx) error {
		var stored map[string]int64
		found, expiry, err := tx.GetWithExpiry(onlineKey, &stored)
		if err == nil && (!found || !expiry.Equal(now.Add(onlineWindow))) {
			t.Fatal("duplicate visit rewrote the presence record")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationPresence(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	check := func(origin, hint string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "http://example.org/api/notifications", strings.NewReader(`{"view":"visitor","restrictions":"0:0"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(sessionHeader, "none")
		if hint != "" {
			r.Header.Set("X-MMS-Presence", hint)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, r)
		return rec
	}
	const here = "http://example.org"
	for _, v := range []struct {
		origin, hint string
		status       int
	}{
		{here, "", 200}, {here, "0", 200}, {"http://other.example", "1", 403},
	} {
		w := check(v.origin, v.hint, nil)
		if w.Code != v.status || w.Header().Get("X-MMS-Online") != "" || len(w.Result().Cookies()) != 0 {
			t.Fatal("unexpected presence side effect", v)
		}
	}
	w := check(here, "1", nil)
	cookies := w.Result().Cookies()
	if w.Code != 200 || w.Header().Get("X-MMS-Online") != "1" || w.Header().Get("X-MMS-Client-Version") == "" ||
		w.Header().Get("Cache-Control") != "no-store" || len(cookies) != 1 || cookies[0].Name != "mms_presence" || !cookies[0].HttpOnly {
		t.Fatal("notification did not return an anonymous count and cookie")
	}
	if again := check(here, "1", cookies[0]); again.Header().Get("X-MMS-Online") != "1" {
		t.Fatal("same browser counted twice")
	}
	if other := check(here, "1", nil); other.Header().Get("X-MMS-Online") != "2" {
		t.Fatal("second browser skipped")
	}
	// An unavailable count must leave the notification response usable.
	s.presence.lastErr = context.DeadlineExceeded
	failed := check(here, "1", cookies[0])
	if failed.Code != 200 || failed.Header().Get("X-MMS-Online") != "" || !strings.Contains(failed.Body.String(), `"cursor"`) {
		t.Fatal("presence error changed notification delivery")
	}
}
