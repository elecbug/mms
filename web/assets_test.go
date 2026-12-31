package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestBundleVersion(t *testing.T) {
	files := fstest.MapFS{
		"index.html":      {Data: []byte(`<script src="/app.js"></script>`)},
		"app.js":          {Data: []byte(`import "./board.js";`)},
		"board.js":        {Data: []byte("export const swipe = true;")},
		"controls.css":    {Data: []byte("#wheel { display: grid }")},
		"assets/flag.svg": {Data: []byte("<svg/>")},
	}
	version := buildBundle(files).Version
	for name, file := range files {
		file.ModTime = time.Now()
		if buildBundle(files).Version != version {
			t.Fatalf("timestamp change to %s invalidated the bundle", name)
		}
		original := file.Data
		file.Data = append(file.Data, ' ')
		if buildBundle(files).Version == version {
			t.Fatalf("content change to %s retained the previous version", name)
		}
		file.Data = original
	}
}

func TestIndependentMediaVersions(t *testing.T) {
	const font = "assets/sample.woff2"
	const picture = "assets/home.webp"
	files := fstest.MapFS{
		"index.html": {Data: []byte(`<link href="/assets/sample.woff2"><img src="/assets/home.webp">`)},
		"style.css":  {Data: []byte("src: url(./assets/sample.woff2)")},
		"app.js":     {Data: []byte("run()")},
		font:         {Data: []byte("sample font")},
		picture:      {Data: []byte("sample picture")},
	}
	first := buildBundle(files)
	files["app.js"].Data = []byte("newApp()")
	second := buildBundle(files)
	if first.path("app.js") == second.path("app.js") || first.path(font) != second.path(font) || first.path(picture) != second.path(picture) {
		t.Fatal("a script release should only invalidate the application bundle")
	}
	files[font].Data = []byte("another font")
	third := buildBundle(files)
	if second.path(font) == third.path(font) || second.path(picture) != third.path(picture) {
		t.Fatal("font update affected the wrong media URLs")
	}
	for _, b := range []*bundle{first, second, third} {
		if !bytes.Contains(b.pages["index.html"], []byte(b.path(font))) ||
			!bytes.Contains(b.pages["index.html"], []byte(b.path(picture))) ||
			!bytes.Contains(b.assets["style.css"], []byte(b.path(font))) {
			t.Fatal("preload, CSS and image references disagree")
		}
	}
	rec := httptest.NewRecorder()
	third.ServeHTTP(rec, httptest.NewRequest("GET", second.path(font), nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("another revision's bytes must not be cached under an old URL")
	}
}

func TestCompressedAssets(t *testing.T) {
	fetch := func(method, path, coding, interval string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Accept-Encoding", coding)
		if interval != "" {
			req.Header.Set("Range", interval)
		}
		w := httptest.NewRecorder()
		Client.ServeHTTP(w, req)
		return w
	}
	for _, path := range []string{"/", Client.path("style.css"), "/board.js", Client.path("app.js")} {
		plain := fetch("GET", path, "", "")
		if plain.Header().Get("Vary") != "Accept-Encoding" || plain.Code != 200 {
			t.Fatalf("missing negotiation on %s", path)
		}
		for _, header := range []string{"gzip;q=0, br", "identity, gzip;q=0.4", "x-gzip-extra", "gzip;q=bad", "*;q=0"} {
			resp := fetch("GET", path, header, "")
			if resp.Header().Get("Content-Encoding") != "" || !bytes.Equal(resp.Body.Bytes(), plain.Body.Bytes()) {
				t.Fatalf("unexpected compression for %q on %s", header, path)
			}
		}
		for _, method := range []string{"GET", "HEAD"} {
			res := fetch(method, path, "br, GZIP; q=1.0", "")
			h := res.Header()
			n, err := strconv.Atoi(h.Get("Content-Length"))
			if res.Code != 200 || h.Get("Content-Encoding") != "gzip" || h.Get("Vary") != "Accept-Encoding" ||
				h.Get("Content-Type") != plain.Header().Get("Content-Type") || h.Get("Cache-Control") != plain.Header().Get("Cache-Control") ||
				err != nil || n <= 0 || n >= plain.Body.Len() {
				t.Fatalf("%s %s invalid compressed headers %v", method, path, h)
			}
			if method == "HEAD" {
				if res.Body.Len() != 0 {
					t.Fatal("HEAD returned a body")
				}
				continue
			}
			if n != res.Body.Len() {
				t.Fatal("wrong length for gzip response")
			}
			reader, err := gzip.NewReader(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(reader)
			if err != nil || reader.Close() != nil || !bytes.Equal(data, plain.Body.Bytes()) {
				t.Fatalf("gzip changed content on %s", path)
			}
		}
		part := fetch("GET", path, "gzip", "bytes=1-5")
		if part.Code != http.StatusPartialContent || part.Header().Get("Content-Encoding") != "" || !bytes.Equal(part.Body.Bytes(), plain.Body.Bytes()[1:6]) {
			t.Fatal("range request lost its original byte offsets")
		}
	}
	for name := range Client.assets {
		if !strings.HasSuffix(name, ".woff2") && !strings.HasSuffix(name, ".webp") {
			continue
		}
		w := fetch("GET", Client.path(name), "gzip", "")
		if w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") ||
			!bytes.Equal(w.Body.Bytes(), Client.assets[name]) {
			t.Fatalf("invalid representation of %s", name)
		}
	}
}

func TestDependencyVersions(t *testing.T) {
	files := fstest.MapFS{
		"index.html":       {Data: []byte(`<script src="/app.js"></script><link href="/leaf.js"><link href="/style.css">`)},
		"app.js":           {Data: []byte("import \"./middle.js\";\nimport \"./independent.js\";")},
		"middle.js":        {Data: []byte("export {value} from './leaf.js';")},
		"leaf.js":          {Data: []byte("export const value=1;")},
		"independent.js":   {Data: []byte("export const text='same';")},
		"style.css":        {Data: []byte("body{background:url(./assets/stars.svg)}")},
		"assets/stars.svg": {Data: []byte("<svg/>")},
	}
	before := buildBundle(files)
	files["leaf.js"].Data = []byte("export const value=2;")
	after := buildBundle(files)
	for _, name := range []string{"leaf.js", "middle.js", "app.js"} {
		if before.path(name) == after.path(name) {
			t.Fatalf("stale %s after leaf edit", name)
		}
	}
	for _, name := range []string{"independent.js", "style.css", "assets/stars.svg"} {
		if before.path(name) != after.path(name) {
			t.Fatalf("unrelated %s invalidated", name)
		}
	}
	if !bytes.Contains(after.assets["app.js"], []byte(after.path("middle.js"))) ||
		!bytes.Contains(after.assets["middle.js"], []byte(after.path("leaf.js"))) ||
		!bytes.Contains(after.pages["index.html"], []byte(after.path("leaf.js"))) {
		t.Fatal("import chain missed a dependency or preload")
	}
	files["assets/stars.svg"].Data = []byte("<svg>new</svg>")
	svg := buildBundle(files)
	if svg.path("style.css") == after.path("style.css") || !bytes.Contains(svg.assets["style.css"], []byte(svg.path("assets/stars.svg"))) {
		t.Fatal("stylesheet did not follow a changed image")
	}
	files["leaf.js"].Data = []byte("import \"./middle.js\";")
	cycle := buildBundle(files)
	if !bytes.Contains(cycle.assets["leaf.js"], []byte(cycle.path("middle.js"))) ||
		!bytes.Contains(cycle.assets["middle.js"], []byte(cycle.path("leaf.js"))) ||
		cycle.path("leaf.js") != buildBundle(files).path("leaf.js") {
		t.Fatal("inconsistent cycle resolution")
	}
}

func TestEmbeddedAssetURLs(t *testing.T) {
	relative := regexp.MustCompile(`["']\./[^"']+\.js["']|url\(\s*["']?\./`)
	for name, data := range Client.assets {
		version := Client.Version
		if name != "app.js" && name != "google-button.js" {
			sum := sha256.Sum256(data)
			version = fmt.Sprintf("%x", sum[:16])
		}
		if Client.path(name) != "/static/"+version+"/"+name {
			t.Errorf("wrong version for %s", name)
		}
		if (strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css")) && relative.Match(data) {
			t.Errorf("unresolved local reference in %s", name)
		}
	}
}

func BenchmarkBuildBundle(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if buildBundle(Files).Version != Client.Version {
			b.Fatal("inconsistent bundle version")
		}
	}
}
