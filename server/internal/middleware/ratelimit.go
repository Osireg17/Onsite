package middleware

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/httprate"
)

// PerUserRateLimit limits each authenticated Clerk user to requests per
// window. The limiter is created once, so every operation registered with the
// returned factory draws from the same per-user budget. It must run after
// RequireAuth, which supplies the verified user ID; keying on the user (not
// the IP) means a free account can't dodge the limit by rotating addresses,
// and users behind one NAT don't throttle each other.
//
// The counter is in memory: it is per API instance and resets on deploy. With
// N replicas a user's effective budget is up to N×requests, so this is only a
// hard Judge0 guard while the API runs a single replica. Before scaling the
// API out, back the limiter with shared state (httprate supports a pluggable
// LimitCounter, e.g. Redis).
//
// Requires the chi adapter (uses humachi.Unwrap to reach the raw request).
//
// Signals:
//   - no authenticated user in context → 401 (RequireAuth did not run)
//   - user over their limit → 429 with Retry-After
func PerUserRateLimit(requests int, window time.Duration) AuthFactory {
	limiter := httprate.NewRateLimiter(requests, window)
	return func(api huma.API) func(huma.Context, func(huma.Context)) {
		return func(ctx huma.Context, next func(huma.Context)) {
			userID, ok := UserIDFromContext(ctx.Context())
			if !ok || userID == "" {
				_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
				return
			}
			r, w := humachi.Unwrap(ctx)
			// OnLimit sets the X-RateLimit-* and Retry-After headers on w but
			// writes no body, so the 429 stays in the API's problem+json shape.
			if limiter.OnLimit(w, r, userID) {
				_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "too many requests, please slow down")
				return
			}
			next(ctx)
		}
	}
}

// MaxInFlight caps how many requests may be executing across all users at
// once, for every operation registered with the returned factory. It sheds
// load rather than queueing: a request that finds no free slot is rejected
// immediately, so it never holds a connection open past the server's write
// timeout. Place it after PerUserRateLimit so a throttled user never occupies
// a slot.
//
// Signals:
//   - all slots taken → 503 with Retry-After
func MaxInFlight(n int) AuthFactory {
	slots := make(chan struct{}, n)
	return func(api huma.API) func(huma.Context, func(huma.Context)) {
		return func(ctx huma.Context, next func(huma.Context)) {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				next(ctx)
			default:
				ctx.SetHeader("Retry-After", "5")
				_ = huma.WriteErr(api, ctx, http.StatusServiceUnavailable, "server is busy, please retry shortly")
			}
		}
	}
}

// MaxBodyBytes rejects request bodies over limit with 413. Huma applies
// Operation.MaxBodyBytes to JSON bodies only, not multipart, so multipart
// operations need this. A declared Content-Length is checked up front; a body
// that lies about it or is chunked is cut off by http.MaxBytesReader.
//
// Requires the chi adapter (uses humachi.Unwrap to reach the raw request).
func MaxBodyBytes(limit int64) AuthFactory {
	return func(api huma.API) func(huma.Context, func(huma.Context)) {
		return func(ctx huma.Context, next func(huma.Context)) {
			r, w := humachi.Unwrap(ctx)
			if r.ContentLength > limit {
				_ = huma.WriteErr(api, ctx, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next(ctx)
		}
	}
}
