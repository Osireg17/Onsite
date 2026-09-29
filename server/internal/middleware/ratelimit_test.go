package middleware_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

func newLimitedAPI(t *testing.T, userID *string, factory middleware.AuthFactory) humatest.TestAPI {
	t.Helper()
	api := humatest.Wrap(t, humachi.New(chi.NewRouter(), huma.DefaultConfig("test", "1.0.0")))
	huma.Register(api, huma.Operation{
		Method:      http.MethodGet,
		Path:        "/limited",
		Middlewares: huma.Middlewares{asUser(userID), factory(api)},
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	return api
}

func TestPerUserRateLimit_401WithoutAuthenticatedUser(t *testing.T) {
	api := newLimitedAPI(t, nil, middleware.PerUserRateLimit(10, time.Minute))

	if w := api.Get("/limited"); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestPerUserRateLimit_429OverLimitWithRetryAfter(t *testing.T) {
	user := "user_a"
	api := newLimitedAPI(t, &user, middleware.PerUserRateLimit(2, time.Minute))

	for i := range 2 {
		if w := api.Get("/limited"); w.Code != http.StatusNoContent {
			t.Fatalf("request %d: expected 204, got %d", i+1, w.Code)
		}
	}
	w := api.Get("/limited")

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header")
	}
}

func TestMaxInFlight_ZeroSlotsRejectsWithRetryAfter(t *testing.T) {
	user := "user_a"
	api := newLimitedAPI(t, &user, middleware.MaxInFlight(0))

	w := api.Get("/limited")

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header")
	}
}
