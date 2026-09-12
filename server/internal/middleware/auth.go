package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
)

// RequireAuth verifies the Clerk session JWT from the Authorization header.
// JWKS fetching and caching is handled by the SDK. Returns 401 on missing or
// invalid token; stores verified claims in context on success.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if raw == "" {
			writeUnauthorized(w)
			return
		}
		claims, err := jwt.Verify(r.Context(), &jwt.VerifyParams{Token: raw})
		if err != nil {
			writeUnauthorized(w)
			return
		}
		next.ServeHTTP(w, r.WithContext(clerk.ContextWithSessionClaims(r.Context(), claims)))
	})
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

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
}
