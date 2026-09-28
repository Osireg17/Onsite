package middleware

import "github.com/danielgtaylor/huma/v2"

// BearerScheme is the name of the OpenAPI security scheme that every
// authenticated operation references. Each service registers it in its huma
// config's SecuritySchemes.
const BearerScheme = "bearer"

// AuthFactory builds one auth middleware for an API. RequireAuth satisfies it
// directly; middleware that needs extra input (RequireAdmin) is adapted with a
// closure.
type AuthFactory func(huma.API) func(huma.Context, func(huma.Context))

// Secure declares op as requiring a bearer token in the OpenAPI spec and
// attaches the auth middleware, in the order given: earlier factories run
// first, so authentication must come before authorization.
func Secure(api huma.API, op huma.Operation, auths ...AuthFactory) huma.Operation {
	op.Security = []map[string][]string{{BearerScheme: {}}}
	for _, auth := range auths {
		op.Middlewares = append(op.Middlewares, auth(api))
	}
	return op
}
