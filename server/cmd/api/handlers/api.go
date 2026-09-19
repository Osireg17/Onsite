package handlers

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

const bearerScheme = "bearer"

func NewAPI(r chi.Router, docsEnabled bool) huma.API {
	return humachi.New(r, apiConfig(docsEnabled))
}

func apiConfig(docsEnabled bool) huma.Config {
	cfg := huma.DefaultConfig("Codewalk API", "1.0.0")
	cfg.Info.Description = "Candidate-facing API for the Codewalk practice platform."
	cfg.CreateHooks = nil
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		bearerScheme: {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	if !docsEnabled {
		cfg.DocsPath = ""
		cfg.OpenAPIPath = ""
		cfg.SchemasPath = ""
	}
	return cfg
}

type Deps struct {
	ListProblems          problemLister
	GetProblem            problemFetcher
	ListSubmissionHistory submissionHistoryLister
	CreateSubmission      submissionCreator
	RunTests              runner
}

type authFactory func(huma.API) func(huma.Context, func(huma.Context))

func secure(api huma.API, op huma.Operation, auth authFactory) huma.Operation {
	op.Security = []map[string][]string{{bearerScheme: {}}}
	op.Middlewares = append(op.Middlewares, auth(api))
	return op
}

func Register(api huma.API, d Deps) {
	register(api, d, middleware.RequireAuth)
}

func register(api huma.API, d Deps, auth authFactory) {
	huma.Register(api, secure(api, huma.Operation{
		OperationID: "list-problems",
		Method:      http.MethodGet,
		Path:        "/problems",
		Summary:     "List problems",
		Description: "Returns one page of problems, optionally filtered by difficulty and domain.",
		Tags:        []string{"problems"},
		Errors:      []int{http.StatusUnauthorized},
	}, auth), ListProblemsHandler(d.ListProblems))

	huma.Register(api, secure(api, huma.Operation{
		OperationID: "get-problem",
		Method:      http.MethodGet,
		Path:        "/problems/{id}",
		Summary:     "Get a problem",
		Description: "Returns a problem's candidate-visible files (starter, spec and test files). Reference-solution source files are never included.",
		Tags:        []string{"problems"},
		Errors:      []int{http.StatusUnauthorized, http.StatusNotFound},
	}, auth), GetProblemHandler(d.GetProblem))

	huma.Register(api, secure(api, huma.Operation{
		OperationID: "list-submission-history",
		Method:      http.MethodGet,
		Path:        "/problems/{id}/submissions",
		Summary:     "List submission history",
		Description: "Returns the current user's attempts for one problem, newest first, without submitted files or detailed grading results.",
		Tags:        []string{"submissions"},
		Errors:      []int{http.StatusUnauthorized, http.StatusNotFound},
	}, auth), ListSubmissionHistoryHandler(d.ListSubmissionHistory))

	huma.Register(api, secure(api, huma.Operation{
		OperationID:   "create-submission",
		Method:        http.MethodPost,
		Path:          "/submissions",
		Summary:       "Submit a solution",
		Description:   "Grades the submitted files against the problem's canonical tests and stores the attempt.",
		Tags:          []string{"submissions"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusBadGateway},
	}, auth), CreateSubmissionHandler(d.CreateSubmission))

	huma.Register(api, secure(api, huma.Operation{
		OperationID: "run-tests",
		Method:      http.MethodPost,
		Path:        "/runs",
		Summary:     "Run tests",
		Description: "Grades the submitted files against the problem's canonical tests without persisting the attempt. Use this while iterating; use create-submission to finalize.",
		Tags:        []string{"submissions"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusBadGateway},
	}, auth), RunTestsHandler(d.RunTests))
}
