// Package web embeds the browser UI that the HTTP server serves at /ui/.
package web

import "embed"

//go:embed static
var Files embed.FS
