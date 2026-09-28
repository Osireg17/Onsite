package handlers

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

// serverError is the message every unexpected failure returns to the caller;
// the real cause goes to the log with the request's correlation ID.
const serverError = "Server Error"

func NewAPI(r chi.Router, docsEnabled bool) huma.API {
	return humachi.New(r, apiConfig(docsEnabled))
}

func apiConfig(docsEnabled bool) huma.Config {
	cfg := huma.DefaultConfig("Codewalk Admin API", "1.0.0")
	cfg.Info.Description = "Operator-facing API for browsing the problem corpus and managing content generation."
	cfg.CreateHooks = nil
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		middleware.BearerScheme: {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	if !docsEnabled {
		cfg.DocsPath = ""
		cfg.OpenAPIPath = ""
		cfg.SchemasPath = ""
	}
	return cfg
}

type Deps struct {
	ListProblems problemLister
	ListRuns     runLister
	StartRun     runStarter
}

// Register mounts the admin operations. Every operation requires a verified
// Clerk session and membership in allowed (see middleware.RequireAdmin).
func Register(api huma.API, d Deps, allowed map[string]struct{}) {
	register(api, d, middleware.RequireAuth, adminOnly(allowed))
}

// adminOnly adapts RequireAdmin, which needs the allowlist, to the
// AuthFactory shape Secure expects.
func adminOnly(allowed map[string]struct{}) middleware.AuthFactory {
	return func(api huma.API) func(huma.Context, func(huma.Context)) {
		return middleware.RequireAdmin(api, allowed)
	}
}

// register takes the auth layers explicitly so tests can substitute a fake
// authentication step. Authentication must come before authorization.
func register(api huma.API, d Deps, auths ...middleware.AuthFactory) {
	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID: "admin-list-problems",
		Method:      http.MethodGet,
		Path:        "/problems",
		Summary:     "List all problems",
		Description: "Returns one page of every problem in the corpus, newest first.",
		Tags:        []string{"problems"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
	}, auths...), ListProblemsHandler(d.ListProblems))

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID: "admin-list-runs",
		Method:      http.MethodGet,
		Path:        "/runs",
		Summary:     "List generation runs",
		Description: "Returns one page of generation runs, newest first, including QA rejection reasons and failures.",
		Tags:        []string{"generation"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
	}, auths...), ListRunsHandler(d.ListRuns))

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID:   "admin-start-generation",
		Method:        http.MethodPost,
		Path:          "/generate",
		Summary:       "Start a generation run",
		Description:   "Queues one generation run. Only one run may be active at a time.",
		Tags:          []string{"generation"},
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict},
	}, auths...), StartGenerationHandler(d.StartRun))
}
