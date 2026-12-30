package web_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"toyoko/internal/server/web"
)

// The UI is often opened through a slow tunnel, so scripts must be sent
// compressed, but only to clients that can read that.
func TestCompressedFiles(t *testing.T) {
	script := strings.Repeat("console.log('toyoko');", 500)
	h := web.Handler(fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html>")},
		"assets/a-1.js":     {Data: []byte(script)},
		"assets/a-1.css":    {Data: []byte(".a{}")},
		"assets/font.woff2": {Data: []byte("font")},
	})
	tests := []struct {
		path, accept, want, contentType string
		gzip                            bool
	}{
		{"/assets/a-1.js", "gzip, deflate, br", script, "text/javascript", true},
		{"/assets/a-1.css", "gzip", ".a{}", "text/css", true},
		{"/assets/a-1.js", "", script, "text/javascript", false},
		{"/assets/font.woff2", "gzip", "font", "", false},
		{"/", "gzip", "<!doctype html>", "text/html", false},
	}
	for _, tt := range tests {
		t.Run(tt.path+" "+tt.accept, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Header.Set("Accept-Encoding", tt.accept)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || (rec.Header().Get("Content-Encoding") == "gzip") != tt.gzip {
				t.Fatalf("status %d, headers %v; want gzip %t", rec.Code, rec.Header(), tt.gzip)
			}
			// Browsers refuse a script or style of the wrong type.
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, tt.contentType) {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			// Without it a proxy could give the compressed file to anyone.
			if strings.HasSuffix(tt.path, ".js") && rec.Header().Get("Vary") != "Accept-Encoding" {
				t.Errorf("Vary = %q", rec.Header().Get("Vary"))
			}
			if tt.gzip && rec.Body.Len() >= len(script) {
				t.Errorf("sent %d bytes, not smaller than the file", rec.Body.Len())
			}
			var body io.Reader = rec.Body
			if tt.gzip {
				zip, err := gzip.NewReader(rec.Body)
				if err != nil {
					t.Fatal(err)
				}
				body = zip
			}
			if got, err := io.ReadAll(body); err != nil || string(got) != tt.want {
				t.Errorf("body = %.40q, %v", got, err)
			}
		})
	}
}
