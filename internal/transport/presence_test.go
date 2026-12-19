package transport

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/game"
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
