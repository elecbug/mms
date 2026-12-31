package transport

import (
	"bytes"
	"crypto/sha256"
	"fmt"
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
		"/":            {"app.js", "i18n.js", "controls.css", "assets/mine.svg"},
		"/google.html": {"google-button.js", "google-button.css"},
	} {
		html := get(path, 200, "no-store").Body.String()
		if path == "/" && (!strings.Contains(html, `href="/"`) || !strings.Contains(html, `href="https://github.com/elecbug/mms"`)) {
			t.Fatal("navigation was rewritten as an asset")
		}
		for _, file := range files {
			want := prefix + file
			if file != "app.js" && file != "google-button.js" {
				data := get("/"+file, 200, "no-cache").Body.Bytes()
				sum := sha256.Sum256(data)
				want = fmt.Sprintf("/static/%x/%s", sum[:16], file)
			}
			if !strings.Contains(html, `"`+want+`"`) {
				t.Errorf("%s missing versioned %s", path, file)
			}
		}
	}
	const immutable = "public, max-age=31536000, immutable"
	page := get("/", 200, "no-store").Body.String()
	style := get(prefix+"style.css", 200, immutable).Body.String()
	for _, file := range []string{
		"assets/MMSInterface.woff2", "assets/MMSInterface-Bold.woff2", "assets/duel.webp",
		"assets/Galmuri11.woff2", "assets/Galmuri11-Bold.woff2",
	} {
		body := get("/"+file, 200, "no-cache").Body.Bytes()
		sum := sha256.Sum256(body)
		path := fmt.Sprintf("/static/%x/%s", sum[:16], file)
		preloaded := !strings.HasPrefix(file, "assets/Galmuri11")
		if strings.Contains(page, `"`+path+`"`) != preloaded || strings.HasSuffix(file, ".woff2") && !strings.Contains(style, "url("+path+")") ||
			!bytes.Equal(get(path, 200, immutable).Body.Bytes(), body) {
			t.Errorf("missing content-addressed media %s", file)
		}
	}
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
