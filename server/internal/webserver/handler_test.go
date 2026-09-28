package webserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

var unusedTarget = &url.URL{Scheme: "http", Host: "unused.invalid"}

func newStaticDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>spa shell</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log('hi')"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHandlerLiveness(t *testing.T) {
	h := NewHandler(unusedTarget, unusedTarget, newStaticDir(t))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/live", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandlerReadinessProxiesAPIStatus(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	NewHandler(target, unusedTarget, newStaticDir(t)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestHandlerServesRealFile(t *testing.T) {
	h := NewHandler(unusedTarget, unusedTarget, newStaticDir(t))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "console.log('hi')" {
		t.Fatalf("body = %q, want the real file's contents", rec.Body.String())
	}
}

// A deep client-side route (no matching file on disk) must fall back to
// index.html so TanStack Router's client-side routing can take over —
// otherwise refreshing on e.g. /problems/123 404s instead of loading the app.
func TestHandlerFallsBackToIndexForUnknownPath(t *testing.T) {
	h := NewHandler(unusedTarget, unusedTarget, newStaticDir(t))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/problems/123", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "<html>spa shell</html>" {
		t.Fatalf("body = %q, want the index.html shell", rec.Body.String())
	}
}

// /api/* must reach the target with the "/api" prefix stripped, mirroring
// vite.config.ts's dev-server proxy rewrite so both environments hit the
// same API paths.
func TestHandlerStripsAPIPrefixWhenProxying(t *testing.T) {
	var gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(target, unusedTarget, newStaticDir(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/problems/123", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/problems/123" {
		t.Fatalf("upstream saw path %q, want /problems/123", gotPath)
	}
}

// /admin-api/* must reach the admin target, not the api target, with the
// "/admin-api" prefix stripped.
func TestHandlerRoutesAdminAPIToAdminTarget(t *testing.T) {
	var apiHit bool
	apiUpstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { apiHit = true }))
	defer apiUpstream.Close()
	var gotPath string
	adminUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer adminUpstream.Close()

	apiTarget, err := url.Parse(apiUpstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	adminTarget, err := url.Parse(adminUpstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(apiTarget, adminTarget, newStaticDir(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin-api/generate", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/generate" {
		t.Fatalf("admin upstream saw path %q, want /generate", gotPath)
	}
	if apiHit {
		t.Fatal("/admin-api/* must not reach the api service")
	}
}

// The SPA's own /admin page is a client-side route, distinct from the
// /admin-api proxy, so it must still get the index.html shell.
func TestHandlerServesSPAForAdminPage(t *testing.T) {
	h := NewHandler(unusedTarget, unusedTarget, newStaticDir(t))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "<html>spa shell</html>" {
		t.Fatalf("status = %d body = %q, want the index.html shell", rec.Code, rec.Body.String())
	}
}
