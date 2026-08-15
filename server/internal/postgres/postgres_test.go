package postgres

import (
	"context"
	"strings"
	"testing"
)

func TestNewPool_FailsFastOnMalformedConnectionString(t *testing.T) {
	_, err := NewPool(context.Background(), "not a valid connection string")
	if err == nil {
		t.Fatal("expected an error for a malformed connection string, got nil")
	}
	if !strings.Contains(err.Error(), "parsing connection config") {
		t.Fatalf("expected a connection-config parse error, got %q", err.Error())
	}
}

func TestNewPool_FailsFastOnUnreachableDatabase(t *testing.T) {
	// A syntactically valid connection string pointing at a port nothing is
	// listening on — proves Ping is actually called, not just New.
	_, err := NewPool(context.Background(), "postgres://user:pass@127.0.0.1:1/db")
	if err == nil {
		t.Fatal("expected an error for an unreachable database, got nil")
	}
	if !strings.Contains(err.Error(), "connecting to database") {
		t.Fatalf("expected a connection error, got %q", err.Error())
	}
}
