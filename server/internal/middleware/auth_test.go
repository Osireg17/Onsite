package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

func TestRequireAuth_MissingToken(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := middleware.RequireAuth(next)

	req := httptest.NewRequest(http.MethodGet, "/problems", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestUserIDFromContext_ReturnsSubjectClaim(t *testing.T) {
	claims := &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: "user_123"}}
	ctx := clerk.ContextWithSessionClaims(context.Background(), claims)

	id, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		t.Fatal("expected ok=true")
	}
	if id != "user_123" {
		t.Errorf("expected user_123, got %q", id)
	}
}

func TestUserIDFromContext_FalseWhenNoClaims(t *testing.T) {
	_, ok := middleware.UserIDFromContext(context.Background())
	if ok {
		t.Fatal("expected ok=false when RequireAuth never ran")
	}
}

func TestRequireAuth_MalformedToken(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := middleware.RequireAuth(next)

	req := httptest.NewRequest(http.MethodGet, "/problems", nil)
	req.Header.Set("Authorization", "Bearer not.a.valid.jwt")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}
