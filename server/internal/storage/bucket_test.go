package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUploadWithContentType_SetsHeader(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(context.Background(), server.URL, "us-east-1", "b", "k", "s")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.UploadWithContentType(context.Background(), "x.png", []byte("x"), "image/png"); err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if got != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", got)
	}
}
