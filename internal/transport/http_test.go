package transport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
)

func testServer(t *testing.T, cfg game.Config) (*Server, *httptest.Server) {
	t.Helper()
	db, err := storage.OpenFile(filepath.Join(t.TempDir(), "transport.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, Options{Game: cfg, Account: identity.Options()})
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

func request(t *testing.T, server *httptest.Server, path, body string, cookie *http.Cookie, want int, extra ...*http.Cookie) ([]byte, *http.Cookie) {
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
	for _, c := range extra {
		req.AddCookie(c)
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

func googleProof(t *testing.T, server *httptest.Server, intent, subject string, session *http.Cookie, wantCode string) (string, *http.Cookie) {
	t.Helper()
	body, cookie := request(t, server, "/api/auth/google-nonce", `{"intent":"`+intent+`"}`, session, 200)
	var challenge struct{ Nonce string }
	if err := json.Unmarshal(body, &challenge); err != nil || cookie == nil || !cookie.HttpOnly || cookie.Value == challenge.Nonce {
		t.Fatal("unsafe Google challenge", err)
	}
	credentials, _ := json.Marshal(map[string]string{"intent": intent, "credential": subject + "|" + challenge.Nonce})
	request(t, server, "/api/auth/google-verify", string(credentials), session, 401)
	status := http.StatusOK
	if wantCode != "" {
		status = http.StatusConflict
	}
	body, _ = request(t, server, "/api/auth/google-verify", string(credentials), session, status, cookie)
	var verified struct{ Proof, Code string }
	if err := json.Unmarshal(body, &verified); err != nil || verified.Code != wantCode ||
		(wantCode == "" && len(verified.Proof) != 43) || (wantCode != "" && verified.Proof != "") {
		t.Fatalf("unexpected Google %s verification: %s", intent, body)
	}
	return verified.Proof, cookie
}

func signup(t *testing.T, server *httptest.Server, name, password string, session *http.Cookie) ([]byte, *http.Cookie) {
	t.Helper()
	proof, cookie := googleProof(t, server, "signup", name, session, "")
	data, _ := json.Marshal(map[string]string{"name": name, "password": password, "proof": proof})
	user, auth := request(t, server, "/api/auth/signup", string(data), session, 200, cookie)
	request(t, server, "/api/auth/signup", string(data), session, 401, cookie)
	return user, auth
}

func TestGoogleLoginAndSignupAreSeparate(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	request(t, server, "/api/auth/link-login", "{}", guest, 404)
	request(t, server, "/api/auth/continue", "{}", guest, 404)
	request(t, server, "/api/auth/google-nonce", `{"intent":"continue"}`, guest, 401)
	request(t, server, "/api/auth/google-verify", `{"intent":"login","offerLink":true}`, guest, 400)
	request(t, server, "/api/auth/google-nonce", `{"intent":"link"}`, guest, 401)
	request(t, server, "/api/auth/link", "{}", guest, 401)

	googleProof(t, server, "login", "NewCat", guest, "google_unknown")
	proof, cookie := googleProof(t, server, "signup", "NewCat", guest, "")
	data := `{"proof":"` + proof + `","language":"en","avatar":{"hat":"mint"}}`
	request(t, server, "/api/auth/google", data, guest, 401, cookie)
	body, member := request(t, server, "/api/auth/signup", data, guest, 200, cookie)
	var original publicUser
	if err := json.Unmarshal(body, &original); err != nil || !original.Google || original.HasPassword ||
		original.Guest || !strings.HasPrefix(original.Name, "Cat-") || original.Language != "en" || original.Avatar.Hat != "mint" {
		t.Fatalf("unexpected Google-only signup: %s", body)
	}
	request(t, server, "/api/auth/logout", "{}", member, 200)
	googleProof(t, server, "signup", "NewCat", nil, "google_taken")
	proof, cookie = googleProof(t, server, "login", "NewCat", nil, "")
	data = `{"proof":"` + proof + `"}`
	request(t, server, "/api/auth/signup", data, nil, 401, cookie)
	body, _ = request(t, server, "/api/auth/google", data, nil, 200, cookie)
	var returning publicUser
	if err := json.Unmarshal(body, &returning); err != nil || !reflect.DeepEqual(returning, original) {
		t.Fatalf("Google sign-in did not restore the account: %s", body)
	}
}

func TestPublicBundleAndSession(t *testing.T) {
	_, server := testServer(t, game.DefaultConfig())
	for _, path := range []string{"/", "/app.js", "/i18n.js", "/en.js", "/google.html", "/google-button.js", "/google-button.css",
		"/avatar.js", "/cat-catalog.js", "/closet.js", "/closet.css", "/assets/cat-stage.svg",
		"/game.css", "/stats.js", "/stats.css", "/presence.js", "/assets/blue.svg", "/assets/duel.webp", "/livez", "/healthz",
	} {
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
	request(t, server, "/api/auth/signup", `{"name":"Alice","password":"1234567890"}`, guest, 401)
	request(t, server, "/api/auth/language", `{"language":"en"}`, guest, 401)
	b, cookie := signup(t, server, "Alice", "1234567890", guest)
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
	request(t, server, "/api/auth/language", `{"language":"fr"}`, cookie, 400)
	request(t, server, "/api/auth/language", `{"language":"en"}`, cookie, 200)
	request(t, server, "/api/auth/avatar", `{"avatar":{"hat":"unsafe"}}`, cookie, 400)
	request(t, server, "/api/auth/avatar", `{"avatar":{"head":"trophy"}}`, cookie, 403)
	request(t, server, "/api/auth/avatar", `{"wardrobe":[null,{"head":"trophy"}]}`, cookie, 403)
	request(t, server, "/api/auth/avatar", `{"inventory":{"quick10":{"grantedAt":1}}}`, cookie, 400)
	request(t, server, "/api/auth/avatar", `{"avatar":{"hat":"mint","glasses":"round"}}`, cookie, 200)
	b, _ = request(t, server, "/api/auth/session", "", cookie, 200)
	if err := json.Unmarshal(b, &info); err != nil || info.User.Language != "en" || !info.User.Google || !info.User.HasPassword ||
		info.User.Avatar.Hat != "mint" || info.User.Avatar.Glasses != "round" || strings.Contains(string(b), "gmail.com") {
		t.Fatalf("public settings: %s", b)
	}
	_, expired := request(t, server, "/api/auth/logout", "{}", cookie, 200)
	if expired == nil || expired.MaxAge != -1 {
		t.Fatal("client cookie not cleared")
	}
	request(t, server, "/api/profile", "", cookie, 401)
	request(t, server, "/api/auth/login", `{"name":"alice","password":"1234567890"}`, nil, 200)
}

func TestGoogleButtonPolicy(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	for _, path := range []string{"/", "/google.html", "/google-button.js", "/api/auth/session"} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		csp := rec.Header().Get("Content-Security-Policy")
		if path == "/google.html" {
			for _, rule := range []string{
				"frame-ancestors 'self'", "script-src 'self' https://accounts.google.com/gsi/client;",
				"style-src 'self' 'unsafe-inline' https://accounts.google.com/gsi/style;", "img-src 'self' data:;",
			} {
				if !strings.Contains(csp, rule) {
					t.Errorf("missing %s in Google frame", rule)
				}
			}
			if rec.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" || rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
				t.Error("incorrect Google frame headers")
			}
		} else if strings.Contains(csp, "'unsafe-inline'") || strings.Contains(csp, "data:") || strings.Contains(csp, "accounts.google.com") {
			t.Errorf("Google permissions outside button document: %s", path)
		}
	}
}

func TestRateLimitAddress(t *testing.T) {
	for _, tc := range []struct {
		cloud bool
		chain []string
		want  string
	}{
		{false, []string{"192.0.2.1"}, "127.0.0.1"},
		{true, nil, "127.0.0.1"},
		{true, []string{"192.0.2.1, 192.0.2.2"}, "192.0.2.2"},
		{true, []string{"192.0.2.1", "192.0.2.2, 2001:db8::3 "}, "2001:db8::3"},
		{true, []string{"192.0.2.1", "unknown"}, "127.0.0.1"},
	} {
		s := Server{options: Options{CloudRun: tc.cloud}}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = "127.0.0.1:8080"
		for _, line := range tc.chain {
			req.Header.Add("X-Forwarded-For", line)
		}
		if got := s.remoteIP(req); got != tc.want {
			t.Errorf("cloud=%t chain=%v: got %q, want %q", tc.cloud, tc.chain, got, tc.want)
		}
	}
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
