package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// uiBase is where the UI lives; the SPA is built with this base.
const uiBase = "/x/sales/"

// registerUI serves the built SPA under /x/sales/: a file of the build when
// the path names one, else index.html, so a deep link (/x/sales/people/…)
// opens the app at that screen. The bare /x/sales and / go to /x/sales/.
func (s *Server) registerUI(mux *http.ServeMux) {
	mux.HandleFunc("GET /x/sales", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, uiBase, http.StatusFound)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, uiBase, http.StatusFound)
	})
	mux.HandleFunc("GET "+uiBase, s.serveUI)
}

func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	// A page needs a signed-in visitor like the API does; without one the
	// app would load only to show an error.
	if _, err := s.visitor(r); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("Sign in through aeman to open sales.\n"))
		return
	}
	if s.cfg.UI == nil {
		http.Error(w, "this binary was built without the UI (make frontend)", http.StatusNotFound)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, uiBase)
	if rel != "" && !strings.HasSuffix(rel, "/") {
		if data, err := fs.ReadFile(s.cfg.UI, path.Clean(rel)); err == nil {
			if strings.HasPrefix(rel, "assets/") {
				// Vite names a built asset by its content hash.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeContent(w, r, rel, time.Time{}, bytes.NewReader(data))
			return
		}
		if strings.HasPrefix(rel, "assets/") {
			http.NotFound(w, r)
			return
		}
	}
	data, err := fs.ReadFile(s.cfg.UI, "index.html")
	if err != nil {
		http.Error(w, "this binary was built without the UI (make frontend)", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
