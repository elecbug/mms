// Package web embeds only the public client bundle, independent of the server's
// working directory. Runtime data and configuration are never served.
package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed index.html google.html *.js *.css assets/*.webp assets/*.woff2 assets/*.svg assets/LICENSE.txt
var Files embed.FS

// The two entry scripts advertise the full release. Their dependencies
// have content URLs that also account for each referenced file.
var localReference = regexp.MustCompile(`(?m)^(?:import|export)[ \t][^"'\n]*["']\./[\w.-]+\.js["']|url\(\./[\w./-]+\)`)
var Client = buildBundle(Files)

type bundle struct {
	Version  string
	pages    map[string][]byte
	assets   map[string][]byte
	versions map[string]string
	gzipped  map[string][]byte
}

func buildBundle(files fs.FS) *bundle {
	b := &bundle{pages: make(map[string][]byte), assets: make(map[string][]byte)}
	hash := sha256.New()
	// WalkDir visits files in lexical order, independent of build timestamps.
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", name, len(data))
		hash.Write(data)
		if strings.HasSuffix(name, ".html") {
			b.pages[name] = data
		} else {
			b.assets[name] = data
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	b.Version = hex.EncodeToString(hash.Sum(nil)[:16])
	// Only rewrite references to known embedded assets. Navigation links
	// and the separately sandboxed Google page keep their original paths.
	b.versions = make(map[string]string)
	var urls []string
	for _, name := range slices.Sorted(maps.Keys(b.assets)) {
		b.resolve(name)
		urls = append(urls, `"/`+name+`"`, `"`+b.path(name)+`"`)
	}
	rewrite := strings.NewReplacer(urls...)
	for name, page := range b.pages {
		b.pages[name] = []byte(rewrite.Replace(string(page)))
	}
	b.compress()
	return b
}

// Resolve literal local imports and CSS URLs before hashing the served
// bytes. A change therefore invalidates every importer, but independent
// modules can stay in the browser cache. Walk roots in stable order so
// even a cycle gets the same fallback URL in every process.
func (b *bundle) resolve(name string) {
	if v, ok := b.versions[name]; ok {
		if v == "" {
			// A back edge references a module still under construction.
			b.versions[name] = b.Version
		}
		return
	}
	b.versions[name] = ""
	data := b.assets[name]
	local := []byte("./")
	if (strings.HasSuffix(name, ".css") || strings.HasSuffix(name, ".js")) && bytes.Contains(data, local) {
		rewrite := func(ref []byte) []byte {
			i := bytes.Index(ref, local)
			child := string(ref[i+2 : len(ref)-1])
			if _, ok := b.assets[child]; !ok {
				return ref
			}
			b.resolve(child)
			return []byte(string(ref[:i]) + b.path(child) + string(ref[len(ref)-1:]))
		}
		// Most of the client is artwork, translations and game code. Only
		// scan lines with a local path for import or CSS reference syntax.
		var out bytes.Buffer
		out.Grow(len(data))
		for line := range bytes.Lines(data) {
			if bytes.Contains(line, local) {
				line = localReference.ReplaceAllFunc(line, rewrite)
			}
			out.Write(line)
		}
		data = out.Bytes()
		b.assets[name] = data
	}
	if name == "app.js" || name == "google-button.js" {
		b.versions[name] = b.Version
	} else if b.versions[name] == "" {
		sum := sha256.Sum256(data)
		b.versions[name] = hex.EncodeToString(sum[:16])
	}
}

func (b *bundle) path(name string) string {
	return "/static/" + b.versions[name] + "/" + name
}

// Compress only the embedded public files, once per process. No API
// responses, credentials or player content enter this cache.
func (b *bundle) compress() {
	b.gzipped = make(map[string][]byte)
	var buf bytes.Buffer
	z, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	for _, files := range []map[string][]byte{b.pages, b.assets} {
		for name, data := range files {
			if len(data) < 512 || strings.HasSuffix(name, ".woff2") || strings.HasSuffix(name, ".webp") {
				continue
			}
			buf.Reset()
			z.Reset(&buf)
			_, _ = z.Write(data)
			_ = z.Close()
			if buf.Len() < len(data) {
				b.gzipped[name] = bytes.Clone(buf.Bytes())
			}
		}
	}
}

// Use the original bytes for clients without explicit gzip support.
func acceptsGzip(header http.Header) bool {
	var quality, identity float64
	for _, line := range header.Values("Accept-Encoding") {
		for value := range strings.SplitSeq(line, ",") {
			name, params, weighted := strings.Cut(value, ";")
			q := 1.0
			if weighted {
				key, number, _ := strings.Cut(params, "=")
				var err error
				q, err = strconv.ParseFloat(strings.TrimSpace(number), 64)
				if !strings.EqualFold(strings.TrimSpace(key), "q") || err != nil || !(q >= 0 && q <= 1) {
					continue
				}
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "gzip":
				quality = q
			case "identity":
				identity = q
			}
		}
	}
	return quality > 0 && quality >= identity
}

func (b *bundle) serveFile(w http.ResponseWriter, r *http.Request, name string, data []byte) {
	if gz := b.gzipped[name]; gz != nil {
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Header.Get("Range") == "" && acceptsGzip(r.Header) {
			data = gz
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		}
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func (b *bundle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if page, ok := b.pages[name]; ok {
		w.Header().Set("Cache-Control", "no-store")
		b.serveFile(w, r, name, page)
		return
	}
	policy := "no-cache"
	if path, ok := strings.CutPrefix(name, "static/"); ok {
		version, file, _ := strings.Cut(path, "/")
		name = file
		if version == b.Version || version != "" && version == b.versions[name] {
			policy = "public, max-age=31536000, immutable"
		} else {
			// Cloud Run can route a page and its assets to different revisions.
			// Never persist another revision's bytes under the requested hash.
			if len(version) != len(b.Version) {
				http.NotFound(w, r)
				return
			}
			if _, err := hex.DecodeString(version); err != nil {
				http.NotFound(w, r)
				return
			}
			policy = "no-store"
		}
	}
	data, ok := b.assets[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", policy)
	b.serveFile(w, r, name, data)
}
