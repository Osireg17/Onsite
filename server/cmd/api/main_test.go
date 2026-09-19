package main

import (
	"net/http"
	"testing"
	"time"
)

func TestNewServer_ConfiguresAPITimeouts(t *testing.T) {
	srv := newServer(":3000", http.NewServeMux())

	if srv.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("expected 10s ReadHeaderTimeout, got %s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 10*time.Second {
		t.Errorf("expected 10s ReadTimeout, got %s", srv.ReadTimeout)
	}
	if srv.IdleTimeout != 60*time.Second {
		t.Errorf("expected 60s IdleTimeout, got %s", srv.IdleTimeout)
	}
	if srv.WriteTimeout != 75*time.Second {
		t.Errorf("expected 75s WriteTimeout, got %s", srv.WriteTimeout)
	}
	if srv.WriteTimeout <= submissionsGradeTimeoutForTest {
		t.Errorf("expected WriteTimeout to exceed grading timeout, got %s", srv.WriteTimeout)
	}
}

const submissionsGradeTimeoutForTest = 60 * time.Second
