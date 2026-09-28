package middleware_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

// asUser stands in for RequireAuth: it puts verified claims for userID into
// context (or nothing when userID is nil), so RequireAdmin can be tested
// without a real Clerk JWT.
func asUser(userID *string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if userID == nil {
			next(ctx)
			return
		}
		claims := &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: *userID}}
		next(huma.WithContext(ctx, clerk.ContextWithSessionClaims(ctx.Context(), claims)))
	}
}

func newAdminAPI(t *testing.T, userID *string, allowlist string) (humatest.TestAPI, *bool) {
	t.Helper()
	_, api := humatest.New(t)
	reached := false
	huma.Register(api, huma.Operation{
		Method: http.MethodGet,
		Path:   "/admin",
		Middlewares: huma.Middlewares{
			asUser(userID),
			middleware.RequireAdmin(api, middleware.ParseAdminAllowlist(allowlist)),
		},
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		reached = true
		return nil, nil
	})
	return api, &reached
}

func TestParseAdminAllowlist(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want map[string]struct{}
	}{
		{"empty string", "", map[string]struct{}{}},
		{"single", "user_a", map[string]struct{}{"user_a": {}}},
		{"multiple", "user_a,user_b", map[string]struct{}{"user_a": {}, "user_b": {}}},
		{"spaces and trailing comma", "user_a, user_b,", map[string]struct{}{"user_a": {}, "user_b": {}}},
		{"only separators and blanks", " , ,,", map[string]struct{}{}},
		{"duplicates collapse", "user_a,user_a", map[string]struct{}{"user_a": {}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := middleware.ParseAdminAllowlist(tt.raw); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseAdminAllowlist(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestRequireAdmin_AllowsListedUser(t *testing.T) {
	api, reached := newAdminAPI(t, new("user_b"), "user_a, user_b,")

	if resp := api.Get("/admin"); resp.Code != http.StatusOK && resp.Code != http.StatusNoContent {
		t.Fatalf("expected success, got %d", resp.Code)
	}
	if !*reached {
		t.Error("handler should run for an admin")
	}
}

func TestRequireAdmin_RejectsUnlistedUser(t *testing.T) {
	api, reached := newAdminAPI(t, new("user_x"), "user_a,user_b")

	if resp := api.Get("/admin"); resp.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.Code)
	}
	if *reached {
		t.Error("handler must not run for a non-admin")
	}
}

func TestRequireAdmin_EmptyAllowlistAdmitsNobody(t *testing.T) {
	api, reached := newAdminAPI(t, new("user_a"), "")

	if resp := api.Get("/admin"); resp.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.Code)
	}
	if *reached {
		t.Error("handler must not run when nobody is an admin")
	}
}

func TestRequireAdmin_EmptyUserIDNeverMatches(t *testing.T) {
	// A malformed allowlist ("," or " ") must not create an empty-ID admin.
	api, reached := newAdminAPI(t, new(""), ", ,")

	if resp := api.Get("/admin"); resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.Code)
	}
	if *reached {
		t.Error("handler must not run for an empty user ID")
	}
}

func TestRequireAdmin_NoAuthenticatedUser(t *testing.T) {
	api, reached := newAdminAPI(t, nil, "user_a")

	if resp := api.Get("/admin"); resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.Code)
	}
	if *reached {
		t.Error("handler must not run without an authenticated user")
	}
}
