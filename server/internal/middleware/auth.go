package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"github.com/danielgtaylor/huma/v2"
)

// RequireAuth verifies the Clerk session JWT from the Authorization header.
// JWKS fetching and caching is handled by the SDK. Returns 401 on missing or
// invalid token; stores verified claims in context on success.
func RequireAuth(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		raw := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
		if raw == "" {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
			return
		}
		claims, err := jwt.Verify(ctx.Context(), &jwt.VerifyParams{Token: raw})
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(huma.WithContext(ctx, clerk.ContextWithSessionClaims(ctx.Context(), claims)))
	}
}

// UserIDFromContext returns the Clerk subject claim ("sub") that RequireAuth
// stored in context — the Clerk user ID that submissions.user_id (and every
// other user-scoped table) expects. ok is false if RequireAuth never ran on
// this request (defensive — should not happen for any route behind the
// authenticated route group).
func UserIDFromContext(ctx context.Context) (string, bool) {
	claims, ok := clerk.SessionClaimsFromContext(ctx)
	if !ok {
		return "", false
	}
	return claims.Subject, true
}
