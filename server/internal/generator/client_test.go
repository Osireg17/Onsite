package generator

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, nil)
}

func TestStartRun_AcceptedReturnsNewRun(t *testing.T) {
	id := uuid.New()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/generate" {
			t.Errorf("request = %s %s, want POST /generate", r.Method, r.URL.Path)
		}
		writeJSON(w, http.StatusAccepted, enqueueResponse{ID: id, Status: RunStatusQueued})
	})

	got, err := c.StartRun(context.Background())
	if err != nil {
		t.Fatalf("StartRun() error = %v", err)
	}
	if got.RunID != id || got.Status != RunStatusQueued || got.AlreadyActive {
		t.Fatalf("StartRun() = %+v, want new queued run %s", got, id)
	}
}

func TestStartRun_ConflictReturnsActiveRun(t *testing.T) {
	id := uuid.New()
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusConflict, enqueueResponse{ID: id, Status: RunStatusRunning})
	})

	got, err := c.StartRun(context.Background())
	if err != nil {
		t.Fatalf("StartRun() error = %v", err)
	}
	if got.RunID != id || got.Status != RunStatusRunning || !got.AlreadyActive {
		t.Fatalf("StartRun() = %+v, want already-active run %s", got, id)
	}
}

func TestStartRun_ConflictWithoutRunIsStillAlreadyActive(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusConflict, "a generation job is finalizing")
	})

	got, err := c.StartRun(context.Background())
	if err != nil {
		t.Fatalf("StartRun() error = %v", err)
	}
	if !got.AlreadyActive || got.RunID != uuid.Nil {
		t.Fatalf("StartRun() = %+v, want already-active with nil run ID", got)
	}
}

func TestStartRun_UnexpectedStatusIsUpstreamError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError, http.StatusBadGateway} {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, status, "nope")
		})
		if _, err := c.StartRun(context.Background()); !errors.Is(err, ErrUpstream) {
			t.Errorf("status %d: error = %v, want ErrUpstream", status, err)
		}
	}
}

func TestStartRun_UndecodableBodyIsUpstreamError(t *testing.T) {
	for _, status := range []int{http.StatusAccepted, http.StatusConflict} {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("<html>not json</html>"))
		})
		if _, err := c.StartRun(context.Background()); !errors.Is(err, ErrUpstream) {
			t.Errorf("status %d: error = %v, want ErrUpstream", status, err)
		}
	}
}

func TestStartRun_AcceptedWithoutRunIDIsUpstreamError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusAccepted, map[string]string{})
	})
	if _, err := c.StartRun(context.Background()); !errors.Is(err, ErrUpstream) {
		t.Fatalf("error = %v, want ErrUpstream", err)
	}
}

func TestStartRun_UnreachableIsUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	c := NewClient(srv.URL, nil)
	srv.Close()

	if _, err := c.StartRun(context.Background()); !errors.Is(err, ErrUpstream) {
		t.Fatalf("error = %v, want ErrUpstream", err)
	}
}

func TestStartRun_TimeoutIsUpstreamError(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	c := NewClient(srv.URL, &http.Client{Timeout: 50 * time.Millisecond})

	if _, err := c.StartRun(context.Background()); !errors.Is(err, ErrUpstream) {
		t.Fatalf("error = %v, want ErrUpstream", err)
	}
}

func TestNewClient_TrimsTrailingSlash(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		writeJSON(w, http.StatusAccepted, enqueueResponse{ID: uuid.New(), Status: RunStatusQueued})
	}))
	t.Cleanup(srv.Close)

	if _, err := NewClient(srv.URL+"/", nil).StartRun(context.Background()); err != nil {
		t.Fatalf("StartRun() error = %v", err)
	}
	if path != "/generate" {
		t.Fatalf("path = %q, want /generate", path)
	}
}
