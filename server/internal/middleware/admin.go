package middleware

import (
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// ParseAdminAllowlist turns a comma-separated list of Clerk user IDs (the
// ADMIN_USER_IDS env var) into a set. Whitespace around each entry is trimmed
// and empty entries are dropped, so "a, b," yields {a, b}. Dropping empties
// matters: an empty ID in the set could otherwise match a request that has no
// user ID.
func ParseAdminAllowlist(raw string) map[string]struct{} {
	allowed := make(map[string]struct{})
	for id := range strings.SplitSeq(raw, ",") {
		if id = strings.TrimSpace(id); id != "" {
			allowed[id] = struct{}{}
		}
	}
	return allowed
}

// RequireAdmin restricts a route to Clerk users in the allowlist. It must run
// after RequireAuth, which supplies the verified user ID. Fails closed: an
// empty allowlist admits nobody.
//
// Signals:
//   - no authenticated user in context → 401 (RequireAuth did not run)
//   - user not in allowlist → 403
func RequireAdmin(api huma.API, allowed map[string]struct{}) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		userID, ok := UserIDFromContext(ctx.Context())
		if !ok || userID == "" {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
			return
		}
		if _, isAdmin := allowed[userID]; !isAdmin {
			_ = huma.WriteErr(api, ctx, http.StatusForbidden, "forbidden")
			return
		}
		next(ctx)
	}
}
