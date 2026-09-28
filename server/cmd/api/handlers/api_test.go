package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
)

func fakeAuth(userID string) authFactory {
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

func newTestAPI(t *testing.T, d Deps) humatest.TestAPI {
	t.Helper()
	return newTestAPIWithAuth(t, d, fakeAuth("user_123"))
}

func newTestAPIWithAuth(t *testing.T, d Deps, auth authFactory) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t, apiConfig(false))
	register(api, d, auth)
	return api
}

func operations(api huma.API) map[string]*huma.Operation {
	out := map[string]*huma.Operation{}
	for path, item := range api.OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{
			http.MethodGet:    item.Get,
			http.MethodPost:   item.Post,
			http.MethodPut:    item.Put,
			http.MethodPatch:  item.Patch,
			http.MethodDelete: item.Delete,
		} {
			if op != nil {
				out[method+" "+path] = op
			}
		}
	}
	return out
}

var publicOperations = map[string]bool{}

func TestEveryOperationDeclaresSecurity(t *testing.T) {
	api := newTestAPI(t, Deps{})

	ops := operations(api)
	if len(ops) == 0 {
		t.Fatal("no operations registered")
	}
	for name, op := range ops {
		if publicOperations[name] {
			continue
		}
		if len(op.Security) == 0 {
			t.Errorf("%s declares no security requirement; wrap it with middleware.Secure() or add it to publicOperations", name)
		}
	}
}

func TestEveryOperationRejectsMissingToken(t *testing.T) {
	_, api := humatest.New(t, apiConfig(false))
	Register(api, Deps{})

	for name := range operations(api) {
		if publicOperations[name] {
			continue
		}
		method, path, _ := strings.Cut(name, " ")
		path = strings.ReplaceAll(path, "{id}", uuid.NewString())

		resp := api.Do(method, path)

		if resp.Code != http.StatusUnauthorized {
			t.Errorf("%s: expected 401 without a token, got %d", name, resp.Code)
		}
	}
}

func TestUnauthorizedIsProblemJSON(t *testing.T) {
	_, api := humatest.New(t, apiConfig(false))
	Register(api, Deps{})

	resp := api.Get("/problems")

	if ct := resp.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Errorf("expected application/problem+json, got %q", ct)
	}
}

func TestDocsAreServedOnlyWhenEnabled(t *testing.T) {
	for _, path := range []string{"/docs", "/openapi.yaml", "/openapi.json"} {
		t.Run(path, func(t *testing.T) {
			_, on := humatest.New(t, apiConfig(true))
			Register(on, Deps{})
			if resp := on.Get(path); resp.Code != http.StatusOK {
				t.Errorf("docs enabled: expected 200 for %s, got %d", path, resp.Code)
			}

			_, off := humatest.New(t, apiConfig(false))
			Register(off, Deps{})
			if resp := off.Get(path); resp.Code != http.StatusNotFound {
				t.Errorf("docs disabled: expected 404 for %s, got %d", path, resp.Code)
			}
		})
	}
}
