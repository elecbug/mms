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
	"net/http"
	"strconv"
	"strings"
	"time"
)

//go:embed index.html google.html *.js *.css assets/*.webp assets/*.woff2 assets/*.svg assets/LICENSE.txt
var Files embed.FS

// All modules share one versioned directory so relative imports and CSS
// references stay in the same release as the entry point.
var Client = buildBundle(Files)

type bundle struct {
	Version string
	pages   map[string][]byte
	assets  map[string][]byte
	media   map[string]string
	gzipped map[string][]byte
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
	// Reuse large, independent binaries across releases. Changing one font
	// must invalidate both its preload and the URL used by the stylesheet.
	b.media = make(map[string]string)
	var css []string
	for name, data := range b.assets {
		if strings.HasSuffix(name, ".woff2") || strings.HasSuffix(name, ".webp") {
			sum := sha256.Sum256(data)
			b.media[name] = hex.EncodeToString(sum[:16])
			css = append(css, "url(./"+name+")", "url("+b.path(name)+")")
		}
	}
	styles := strings.NewReplacer(css...)
	// Only rewrite references to known embedded assets. Navigation links
	// and the separately sandboxed Google page keep their original paths.
	var urls []string
	for name, data := range b.assets {
		urls = append(urls, `"/`+name+`"`, `"`+b.path(name)+`"`)
		if strings.HasSuffix(name, ".css") {
			b.assets[name] = []byte(styles.Replace(string(data)))
		}
	}
	rewrite := strings.NewReplacer(urls...)
	for name, page := range b.pages {
		b.pages[name] = []byte(rewrite.Replace(string(page)))
	}
	b.compress()
	return b
}

func (b *bundle) path(name string) string {
	version := b.media[name]
	if version == "" {
		version = b.Version
	}
	return "/static/" + version + "/" + name
}

// Compress only the embedded public files, once per process. No API
// responses, credentials or player content enter this cache.
func (b *bundle) compress() {
	b.gzipped = make(map[string][]byte)
	var buf bytes.Buffer
	z, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	for _, files := range []map[string][]byte{b.pages, b.assets} {
		for name, data := range files {
			if len(data) < 512 || b.media[name] != "" {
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
		if version == b.Version || version != "" && version == b.media[name] {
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
