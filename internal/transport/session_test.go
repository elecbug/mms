package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/elecbug/mms/internal/game"
)

func TestTabsChangingSession(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	call := func(path, body string, cookie *http.Cookie, marker string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if body != "" {
			method = http.MethodPost
		}
		req := httptest.NewRequest(method, server.URL+path, strings.NewReader(body))
		req.Header.Set("Origin", server.URL)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if marker != "" {
			req.Header.Set(sessionHeader, marker)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s returned %v, want %v with no-store", path, w.Code, want)
		}
		if want == http.StatusConflict {
			var failure struct{ Code string }
			if err := json.Unmarshal(w.Body.Bytes(), &failure); err != nil || failure.Code != "session_changed" ||
				w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "accountId") {
				t.Fatal("stale tab received data or changed cookies")
			}
		}
		return w
	}
	const session = "/api/auth/session"
	if call(session, "", nil, "", 200).Header().Get(sessionHeader) != "none" {
		t.Fatal("browser without cookie needs an explicit marker")
	}
	guest := call("/api/auth/guest", "{}", nil, "none", 200)
	old := guest.Header().Get(sessionHeader)
	cookie := guest.Result().Cookies()[0]
	if old == "" || old == "none" || old == cookie.Value || old != call(session, "", cookie, "", 200).Header().Get(sessionHeader) {
		t.Fatal("guest marker missing, unstable, or exposes cookie")
	}
	_, member := signup(t, server, "Lake", "temporary-test", cookie)
	current := call(session, "", member, "", 200).Header().Get(sessionHeader)
	if current == "" || current == old || current == member.Value {
		t.Fatal("new session did not rotate its marker")
	}
	for _, stale := range []string{old, "none"} {
		call("/api/profile", "", member, stale, 409)
		call("/api/perks/ack", `{"pendingPerks":{"ghost":100}}`, member, stale, 409)
		call("/api/perks/claim", `{"id":"ghost"}`, member, stale, 409)
		call("/api/auth/avatar", `{"avatar":{"hat":"rose"}}`, member, stale, 409)
		call("/api/auth/logout", "{}", member, stale, 409)
		call("/api/auth/guest", "{}", member, stale, 409)
	}
	if strings.Contains(call(session, "", member, "", 200).Body.String(), "rose") {
		t.Fatal("stale tab changed another user's avatar")
	}
	call("/api/profile", "", member, current, 200)
	call("/api/profile", "", nil, current, 409)
	call("/api/auth/language", `{"language":"ko"}`, member, current, 200)
	for _, marker := range []string{old, current} {
		conn := dial(t, server, member, server.URL, "", 101)
		send(t, conn, `{"type":"join","mode":"practice","sessionMarker":"`+marker+`"}`)
		if marker == old {
			if message(t, conn, "error").Code != "session" {
				t.Fatal("accepted stale join")
			}
		} else {
			message(t, conn, "welcome")
			message(t, conn, "state")
			send(t, conn, `{"type":"leave"}`)
			message(t, conn, "left")
		}
	}
	if call("/api/auth/logout", "{}", member, current, 200).Header().Get(sessionHeader) != "none" {
		t.Fatal("logout did not reset marker")
	}
}
