// Package webserver serves the built frontend and reverse-proxies API calls
// through the same origin, so the browser never makes a cross-origin request
// and neither the api nor the admin service needs a public domain or CORS.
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

// NewHandler routes /api/* to apiTarget and /admin-api/* to adminTarget, each
// with its prefix stripped, and serves the SPA for everything else.
func NewHandler(apiTarget, adminTarget *url.URL, staticDir string) http.Handler {
	r := chi.NewRouter()
	r.Use(logging.CorrelateHTTP)

	r.Get("/live", health.LivenessHandler)
	r.Get("/health", health.LivenessHandler) // Compatibility alias; Railway must use /ready.

	proxy := httputil.NewSingleHostReverseProxy(apiTarget)
	r.Get("/ready", proxy.ServeHTTP)
	r.Handle("/api/*", http.StripPrefix("/api", proxy))
	r.Handle("/admin-api/*", http.StripPrefix("/admin-api", httputil.NewSingleHostReverseProxy(adminTarget)))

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
