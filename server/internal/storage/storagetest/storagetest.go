// Package storagetest provides an in-process fake of the S3-compatible bucket
// for tests that need a real storage.Client without a network dependency.
package storagetest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/storage"
)

// NewFakeBucket returns a storage.Client backed by an httptest server acting
// as a minimal S3-compatible endpoint over objects: GET serves from the map,
// PUT writes into it, DELETE removes from it. storage.Client uses path-style
// addressing, so requests look like "/{bucket}/{key...}".
func NewFakeBucket(t *testing.T, objects map[string][]byte) *storage.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)
		if len(parts) < 2 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		key := parts[1]
		switch r.Method {
		case http.MethodGet:
			content, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(content)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[key] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	client, err := storage.NewClient(context.Background(), server.URL, "us-east-1", "test-bucket", "test-key", "test-secret")
	if err != nil {
		t.Fatalf("building fake storage client: %v", err)
	}
	return client
}
