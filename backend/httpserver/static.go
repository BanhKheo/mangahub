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
