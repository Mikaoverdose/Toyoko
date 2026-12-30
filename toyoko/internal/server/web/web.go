// Package web serves the web UI, which is built into the binary.
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"net/http"
	"strings"
	"time"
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

// Files returns the UI that was built into the binary.
func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // only for an invalid path
	}
	return files
}

// Handler serves the UI in files. It needs no login: the login page is part
// of it.
func Handler(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	compressed := compress(files)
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
		if body, ok := compressed[r.URL.Path]; ok {
			w.Header().Set("Vary", "Accept-Encoding")
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeContent(w, r, r.URL.Path, time.Time{}, bytes.NewReader(body))
				return
			}
		}
		server.ServeHTTP(w, r)
	})
}

// compress returns the scripts and styles as gzip, by URL path. They shrink
// to a third, which is most of the wait on a slow connection. Fonts are
// compressed already.
func compress(files fs.FS) map[string][]byte {
	out := map[string][]byte{}
	for _, pattern := range []string{"assets/*.js", "assets/*.css"} {
		names, err := fs.Glob(files, pattern)
		if err != nil {
			panic(err) // only for an invalid pattern
		}
		for _, name := range names {
			data, err := fs.ReadFile(files, name)
			if err != nil {
				continue // the file server answers for it
			}
			var buf bytes.Buffer
			// Writing to memory can't fail.
			zip := gzip.NewWriter(&buf)
			_, _ = zip.Write(data)
			_ = zip.Close()
			out["/"+name] = buf.Bytes()
		}
	}
	return out
}
