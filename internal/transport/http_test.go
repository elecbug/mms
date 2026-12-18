package transport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

func testServer(t *testing.T, cfg game.Config) (*Server, *httptest.Server) {
	t.Helper()
	db, err := storage.OpenFile(filepath.Join(t.TempDir(), "transport.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, Options{Game: cfg, Account: account.Options{SignupMode: "open"}})
	server := httptest.NewServer(s)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*4)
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

func request(t *testing.T, server *httptest.Server, path, body string, cookie *http.Cookie, want int) ([]byte, *http.Cookie) {
	t.Helper()
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", server.URL)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s got %d, want %d: %s", path, res.StatusCode, want, b)
	}
	if strings.HasPrefix(path, "/api/") && res.Header.Get("Cache-Control") != "no-store" {
		t.Error("cacheable API")
	}
	if len(res.Cookies()) != 0 {
		return b, res.Cookies()[0]
	}
	return b, nil
}

func TestPublicBundleAndSession(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	for _, path := range []string{"/", "/app.js", "/game.css", "/assets/duel.webp", "/livez", "/healthz"} {
		request(t, server, path, "", nil, 200)
	}
	for _, path := range []string{"/.env", "/var/mms.db", "/assets/", "/go.mod", "/assets.go"} {
		request(t, server, path, "", nil, 404)
	}
	request(t, server, "/api/profile", "", nil, 401)
	request(t, server, "/api/auth/login", `{"name":"Alice","password":"1234567890"}`, nil, 401)
	request(t, server, "/api/auth/guest", `{"name":"evil","admin":true}`, nil, 400)
	request(t, server, "/api/auth/guest", `{}{}`, nil, 400)
	request(t, server, "/api/auth/guest", `{"name":"`+strings.Repeat("a", 17000)+`"}`, nil, 400)
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	request(t, server, "/api/profile", "", guest, 401)
	b, cookie := request(t, server, "/api/auth/signup", `{"name":"Alice","password":"1234567890"}`, guest, 200)
	if cookie == nil || !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode || cookie.Value == guest.Value {
		t.Fatal("invalid cookie flags or session was not rotated")
	}
	if strings.Contains(string(b), cookie.Value) || strings.Contains(string(b), "1234567890") {
		t.Fatal("leaked credentials")
	}
	b, _ = request(t, server, "/api/auth/session", "", cookie, 200)
	var info struct {
		User       publicUser
		SignupMode string
	}
	if err := json.Unmarshal(b, &info); err != nil || info.User.Name != "Alice" || info.User.Guest || info.SignupMode != "open" {
		t.Fatalf("session: %s", b)
	}
	request(t, server, "/api/profile", "", cookie, 200)
	_, expired := request(t, server, "/api/auth/logout", "{}", cookie, 200)
	if expired == nil || expired.MaxAge != -1 {
		t.Fatal("client cookie not cleared")
	}
	request(t, server, "/api/profile", "", cookie, 401)
	request(t, server, "/api/auth/login", `{"name":"alice","password":"1234567890"}`, nil, 200)
}

func TestOriginAndCloudCookie(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	s.options.SecureCookies = true
	for _, tc := range []struct {
		origin, mime string
		status       int
	}{
		{"", "application/json", 403},
		{"https://other.example", "application/json", 403},
		{"http://multiminesweeper.cloud.run", "application/json", 403},
		{"https://multiminesweeper.cloud.run", "text/plain", 415},
		{"https://multiminesweeper.cloud.run", "application/json", 200},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://multiminesweeper.cloud.run/api/auth/guest", strings.NewReader("{}"))
		req.Header.Set("Content-Type", tc.mime)
		req.Header.Set("Origin", tc.origin)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("origin %q got %d", tc.origin, rec.Code)
		}
		if rec.Code == 200 {
			c := rec.Result().Cookies()[0]
			if c.Name != "__Host-mms_session" || !c.Secure || !c.HttpOnly || c.Domain != "" || rec.Header().Get("Strict-Transport-Security") == "" {
				t.Fatal("production cookie or HSTS missing")
			}
			if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Fatal("missing frame restriction")
			}
		}
	}
}
