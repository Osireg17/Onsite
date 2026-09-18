package middleware_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

func newProtectedAPI(t *testing.T) (humatest.TestAPI, *bool) {
	t.Helper()
	_, api := humatest.New(t)
	reached := false
	huma.Register(api, huma.Operation{
		Method:      http.MethodGet,
		Path:        "/protected",
		Middlewares: huma.Middlewares{middleware.RequireAuth(api)},
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		reached = true
		return nil, nil
	})
	return api, &reached
}

func TestRequireAuth_MissingToken(t *testing.T) {
	api, reached := newProtectedAPI(t)

	resp := api.Get("/protected")

	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.Code)
	}
	if ct := resp.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Errorf("expected problem+json error body, got Content-Type %q", ct)
	}
	if *reached {
		t.Error("handler must not run without a token")
	}
}

func TestRequireAuth_MalformedToken(t *testing.T) {
	api, reached := newProtectedAPI(t)

	resp := api.Get("/protected", "Authorization: Bearer not.a.valid.jwt")

	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.Code)
	}
	if *reached {
		t.Error("handler must not run with an invalid token")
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
