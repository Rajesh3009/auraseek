package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// DistFS contains all compiled static assets from Astro (ui/dist).
//
//go:embed all:dist
var DistFS embed.FS

// Handler returns an http.Handler that serves the embedded Astro MPA.
func Handler() http.Handler {
	subFS, err := fs.Sub(DistFS, "dist")
	if err != nil {
		panic(err)
	}

	fileServer := http.FileServer(http.FS(subFS))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := strings.TrimPrefix(r.URL.Path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		// Check if file directly exists
		if f, err := subFS.Open(cleanPath); err == nil {
			f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}

		// Check if path/index.html exists (for directory-based Astro routes like /admin)
		dirIndex := strings.TrimSuffix(cleanPath, "/") + "/index.html"
		if f, err := subFS.Open(dirIndex); err == nil {
			f.Close()
			r.URL.Path = "/" + strings.TrimSuffix(cleanPath, "/") + "/"
			fileServer.ServeHTTP(w, r)
			return
		}

		// Fallback to root index.html
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	})
}
