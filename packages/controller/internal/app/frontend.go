//go:build !dev

package app

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const (
	uiContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; " +
		"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	uiReferrerPolicy = "no-referrer"
	uiFrameOptions   = "DENY"
)

//go:embed all:dist
var dist embed.FS

func registerFrontend(mux *http.ServeMux) {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServerFS(root)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", uiContentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", uiFrameOptions)
		h.Set("Referrer-Policy", uiReferrerPolicy)
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if info, statErr := fs.Stat(root, name); statErr != nil || info.IsDir() && name != "index.html" {
			if _, indexErr := fs.Stat(root, path.Join(name, "index.html")); indexErr != nil {
				r.URL.Path = "/"
			}
		}
		files.ServeHTTP(w, r)
	})
}
