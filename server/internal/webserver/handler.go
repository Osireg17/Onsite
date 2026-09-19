// Package webserver serves the built frontend and reverse-proxies API calls
// through the same origin, so the browser never makes a cross-origin request
// and the api service never needs a public domain or CORS.
package webserver

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/internal/health"
	"github.com/osiobomighie/onsite/server/internal/logging"
)

func NewHandler(apiTarget *url.URL, staticDir string) http.Handler {
	r := chi.NewRouter()
	r.Use(logging.CorrelateHTTP)

	r.Get("/live", health.LivenessHandler)
	r.Get("/health", health.LivenessHandler) // Compatibility alias; Railway must use /ready.

	proxy := httputil.NewSingleHostReverseProxy(apiTarget)
	r.Get("/ready", proxy.ServeHTTP)
	r.Handle("/api/*", http.StripPrefix("/api", proxy))

	r.Handle("/*", spaFileServer(staticDir))

	return r
}

func spaFileServer(staticDir string) http.Handler {
	fileServer := http.FileServer(http.Dir(staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested := filepath.Join(staticDir, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(requested); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
	})
}
