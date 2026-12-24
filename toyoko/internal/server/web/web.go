// Package web serves the web UI, which is built into the binary.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// dist is a copy of web/dist, put here before building a release. Without it
// the server still builds; in development Vite serves the UI.
//
//go:embed all:dist
var dist embed.FS

// policy lets the page load only its own files, and no other site frame it.
// React Flow, xterm.js and uPlot set inline styles.
const policy = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// Handler serves the UI. It needs no login: the login page is part of it.
func Handler() http.Handler {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // only for an invalid path
	}
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(files, "index.html"); err != nil {
			http.Error(w, "This Toyoko was built without its web UI. In development, open the Vite dev server instead.", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Security-Policy", policy)
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			// Vite puts a hash of the content in these names.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		server.ServeHTTP(w, r)
	})
}
