package httpserver

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// staticUI serves the embedded web UI under /ui with validators (A-12). The
// files have no content hash in their names (there is no build step), so
// HTML, JS and CSS are "no-cache": the browser keeps them but asks every
// time, and an unchanged file costs a 304 without a body. A long max-age
// could mix old and new modules after an update. Fonts and icons rarely
// change, so they may be reused for a day without asking.
//
// The embedded files have no modification time, so the ETag is a hash of
// the content, computed once per file.
func staticUI(files fs.FS) gin.HandlerFunc {
	server := http.StripPrefix("/ui", http.FileServer(http.FS(files)))
	var etags sync.Map // file name → quoted ETag, or "" for a missing file

	etag := func(name string) string {
		if v, ok := etags.Load(name); ok {
			return v.(string)
		}
		tag := ""
		if data, err := fs.ReadFile(files, name); err == nil {
			sum := sha256.Sum256(data)
			tag = `"` + hex.EncodeToString(sum[:8]) + `"`
		}
		etags.Store(name, tag)
		return tag
	}

	return func(c *gin.Context) {
		c.Header("Content-Security-Policy", uiPolicy(c.Request.Host))
		name := strings.TrimPrefix(path.Clean("/"+c.Param("filepath")), "/")
		if name == "" || strings.HasSuffix(c.Param("filepath"), "/") {
			name = path.Join(name, "index.html")
		}
		if tag := etag(name); tag != "" {
			// http.ServeContent answers If-None-Match with 304 by itself
			// once the ETag header is set.
			c.Header("ETag", tag)
			if strings.HasPrefix(name, "fonts/") || (strings.HasPrefix(name, "icons/") && !strings.HasSuffix(name, ".js")) {
				c.Header("Cache-Control", "public, max-age=86400")
			} else {
				c.Header("Cache-Control", "no-cache")
			}
		}
		server.ServeHTTP(c.Writer, c.Request)
	}
}

// uiPolicy is the Content-Security-Policy of the web UI. Everything it loads
// comes from this server: scripts, styles, fonts, and covers and pages
// through the /reader proxy. So the policy allows only 'self', with no
// inline scripts or style attributes (theme/boot.js replaced the one inline
// script; el() sets styles through CSSOM, which a policy does not block).
// The sockets are named with the request's host, because older browsers do
// not let 'self' match ws: and wss:. A Host with anything but host-name
// characters (a ";" would start a new directive) gets 'self' alone.
func uiPolicy(host string) string {
	connect := "'self'"
	if host != "" && strings.Trim(host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-:[]") == "" {
		connect += " ws://" + host + " wss://" + host
	}
	return "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; " +
		"connect-src " + connect + "; " +
		"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
}
