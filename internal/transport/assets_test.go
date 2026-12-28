package transport

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/elecbug/mms/internal/game"
)

func TestClientAssetCaching(t *testing.T) {
	s, _ := testServer(t, game.DefaultConfig())
	get := func(path string, code int, cache string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != code || w.Header().Get("Cache-Control") != cache {
			t.Fatalf("%s: status %d, cache policy %q", path, w.Code, w.Header().Get("Cache-Control"))
		}
		return w
	}
	version := get("/api/auth/session", 200, "no-store").Header().Get("X-MMS-Client-Version")
	if len(version) != 32 {
		t.Fatalf("missing client version: %q", version)
	}
	heartbeat := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/presence", nil)
	req.Header.Set("Origin", "http://"+req.Host)
	s.ServeHTTP(heartbeat, req)
	if heartbeat.Code != 200 || heartbeat.Header().Get("X-MMS-Client-Version") != version {
		t.Fatal("presence and session returned different client versions")
	}
	prefix := "/static/" + version + "/"
	for path, files := range map[string][]string{
		"/":            {"app.js", "i18n.js", "controls.css", "assets/duel.webp", "assets/Galmuri11.woff2"},
		"/google.html": {"google-button.js", "google-button.css"},
	} {
		html := get(path, 200, "no-store").Body.String()
		if path == "/" && (!strings.Contains(html, `href="/"`) || !strings.Contains(html, `href="https://github.com/elecbug/mms"`)) {
			t.Fatal("navigation was rewritten as an asset")
		}
		for _, file := range files {
			if !strings.Contains(html, `"`+prefix+file+`"`) {
				t.Errorf("%s missing versioned %s", path, file)
			}
		}
	}
	const immutable = "public, max-age=31536000, immutable"
	for _, name := range []string{"app.js", "board.js", "controls.css", "assets/flag.svg", "assets/Galmuri11.woff2", "google-button.js"} {
		current := get(prefix+name, 200, immutable)
		legacy := get("/"+name, 200, "no-cache")
		if !bytes.Equal(current.Body.Bytes(), legacy.Body.Bytes()) {
			t.Errorf("versioned and legacy copies of %s differ", name)
		}
	}
	get("/static/"+strings.Repeat("0", 32)+"/board.js", 200, "no-store")
	for _, path := range []string{"/static/", "/static/invalid/board.js", prefix, prefix + "assets/", prefix + "index.html",
		prefix + "google.html", prefix + "assets.go", prefix + "missing.css", prefix + "api/auth/session"} {
		get(path, 404, "no-cache")
	}
}
