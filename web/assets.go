// Package web embeds only the public client bundle, independent of the server's
// working directory. Runtime data and configuration are never served.
package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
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
	var urls []string
	for name := range b.assets {
		urls = append(urls, `"/`+name+`"`, `"/static/`+b.Version+`/`+name+`"`)
	}
	rewrite := strings.NewReplacer(urls...)
	for name, page := range b.pages {
		b.pages[name] = []byte(rewrite.Replace(string(page)))
	}
	return b
}

func (b *bundle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if page, ok := b.pages[name]; ok {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(page))
		return
	}
	policy := "no-cache"
	if path, ok := strings.CutPrefix(name, "static/"); ok {
		version, file, _ := strings.Cut(path, "/")
		name = file
		if version == b.Version {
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
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}
