package server

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed all:assets
var assets embed.FS

// viewer serves the app. Embedded in the binary, so installing KnockBot
// installs the viewer - there is no second thing to deploy and no way for the
// two to be different versions.
func (s *Server) viewer(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	b, err := assets.ReadFile("assets/" + path)
	if err != nil {
		// Anything unknown is the app again, so a refresh on a sub-path works.
		b, err = assets.ReadFile("assets/index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		path = "index.html"
	}
	switch {
	case strings.HasSuffix(path, ".html"):
		w.Header().Set("content-type", "text/html; charset=utf-8")
	case strings.HasSuffix(path, ".css"):
		w.Header().Set("content-type", "text/css; charset=utf-8")
	case strings.HasSuffix(path, ".js"):
		w.Header().Set("content-type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(path, ".svg"):
		w.Header().Set("content-type", "image/svg+xml")
	case strings.HasSuffix(path, ".webmanifest"):
		w.Header().Set("content-type", "application/manifest+json")
	}
	// The viewer is local only and changes with the binary; caching it just
	// means restarting and still seeing yesterday's app.
	w.Header().Set("cache-control", "no-store")
	_, _ = w.Write(b)
}
