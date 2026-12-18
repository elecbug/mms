// Package web embeds only the public client bundle, independent of the server's
// working directory. Runtime data and configuration are never served.
package web

import "embed"

//go:embed index.html google.html *.js *.css assets/*.webp assets/*.woff2 assets/*.svg assets/LICENSE.txt
var Files embed.FS
