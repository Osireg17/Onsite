package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/osiobomighie/onsite/server/internal/generator"
	"github.com/osiobomighie/onsite/server/internal/middleware"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

const testAdminID = "user_admin"

func fakeAuth(userID string) middleware.AuthFactory {
	return func(huma.API) func(huma.Context, func(huma.Context)) {
		return func(ctx huma.Context, next func(huma.Context)) {
			claims := &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: userID}}
			next(huma.WithContext(ctx, clerk.ContextWithSessionClaims(ctx.Context(), claims)))
		}
	}
}

func noClaimsAuth(huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) { next(ctx) }
}

// newTestAPIAs wires the real admin authorization behind a fake
// authentication step that yields userID (or no user at all for noClaimsAuth).
func newTestAPIAs(t *testing.T, d Deps, auth middleware.AuthFactory) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t, apiConfig(false))
	register(api, d, auth, adminOnly(middleware.ParseAdminAllowlist(testAdminID)))
	return api
}

func newTestAPI(t *testing.T, d Deps) humatest.TestAPI {
	t.Helper()
	return newTestAPIAs(t, d, fakeAuth(testAdminID))
}

// trackingDeps returns Deps whose functions record whether they ran, to prove
// authorization stops a request before any work happens.
func trackingDeps(called *bool) Deps {
	return Deps{
		ListProblems: func(context.Context, problems.ListParams) ([]problems.Problem, int, error) {
			*called = true
			return nil, 0, nil
		},
		ListRuns: func(context.Context, int, int) ([]generator.Run, int, error) {
			*called = true
			return nil, 0, nil
		},
		StartRun: func(context.Context) (generator.StartResult, error) {
			*called = true
			return generator.StartResult{}, nil
		},
	}
}

func operations(api huma.API) map[string]*huma.Operation {
	out := map[string]*huma.Operation{}
	for path, item := range api.OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{
			http.MethodGet:  item.Get,
			http.MethodPost: item.Post,
		} {
			if op != nil {
				out[method+" "+path] = op
			}
		}
	}
	return out
}

var adminRoutes = []struct{ method, path string }{
	{http.MethodGet, "/problems"},
	{http.MethodGet, "/runs"},
	{http.MethodPost, "/generate"},
}

func TestEveryOperationDeclaresSecurityAndAuthErrors(t *testing.T) {
	api := newTestAPI(t, Deps{})

	ops := operations(api)
	if len(ops) != len(adminRoutes) {
		t.Fatalf("registered %d operations, want %d", len(ops), len(adminRoutes))
	}
	for name, op := range ops {
		if len(op.Security) == 0 {
			t.Errorf("%s declares no security requirement", name)
		}
		for _, status := range []string{"401", "403"} {
			if _, ok := op.Responses[status]; !ok {
				t.Errorf("%s does not document a %s response", name, status)
			}
		}
	}
}

func TestEveryRoute_403ForNonAdmin(t *testing.T) {
	for _, route := range adminRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			var called bool
			api := newTestAPIAs(t, trackingDeps(&called), fakeAuth("user_someone_else"))

			resp := api.Do(route.method, route.path)

			if resp.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d", resp.Code)
			}
			if called {
				t.Error("dependency must not run for a non-admin")
			}
		})
	}
}

func TestEveryRoute_401WithoutAuthenticatedUser(t *testing.T) {
	for _, route := range adminRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			var called bool
			api := newTestAPIAs(t, trackingDeps(&called), noClaimsAuth)

			resp := api.Do(route.method, route.path)

			if resp.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d", resp.Code)
			}
			if called {
				t.Error("dependency must not run without an authenticated user")
			}
		})
	}
}
