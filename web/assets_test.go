package web

import (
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
