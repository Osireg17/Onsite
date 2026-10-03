package handlers

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/internal/bugreports"
	"github.com/osiobomighie/onsite/server/internal/middleware"
)

func NewAPI(r chi.Router, docsEnabled bool) huma.API {
	return humachi.New(r, apiConfig(docsEnabled))
}

func apiConfig(docsEnabled bool) huma.Config {
	cfg := huma.DefaultConfig("Codewalk API", "1.0.0")
	cfg.Info.Description = "Candidate-facing API for the Codewalk practice platform."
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
	ListProblems          problemLister
	GetProblem            problemFetcher
	ListSubmissionHistory submissionHistoryLister
	CreateSubmission      submissionCreator
	RunTests              runner
	ReportBug             bugReporter
}

type authFactory = middleware.AuthFactory

// maxGradingBodyBytes bounds the request body of the two Judge0-backed
// operations. It is the aggregate cap across all files: the per-file and
// file-count caps live in submissions.ValidateCandidateFiles. Huma rejects a
// larger body with 413 before decoding it.
const maxGradingBodyBytes = 2 << 20

// maxBugReportBodyBytes is the image cap plus headroom for the text fields and
// multipart framing.
const maxBugReportBodyBytes = bugreports.MaxImageBytes + 64<<10

const (
	bugReportsPerWindow  = 10
	bugReportWindow      = time.Hour
	bugReportReadTimeout = 30 * time.Second
)

// GradingLimits protects the Judge0 quota shared by create-submission and
// run-tests.
type GradingLimits struct {
	// RequestsPerWindow is each user's budget across both operations.
	RequestsPerWindow int
	Window            time.Duration
	// MaxInFlight caps concurrent grading requests across all users.
	MaxInFlight int
}

// DefaultGradingLimits are far above what a candidate editing between runs
// needs, yet stop a scripted loop within seconds. cmd/api lets the operator
// override them from the environment.
var DefaultGradingLimits = GradingLimits{RequestsPerWindow: 30, Window: time.Minute, MaxInFlight: 50}

func Register(api huma.API, d Deps, limits GradingLimits) {
	register(api, d, middleware.RequireAuth, limits)
}

func register(api huma.API, d Deps, auth authFactory, limits GradingLimits) {
	// Created once so both grading operations share one per-user budget and
	// one in-flight pool. Order matters: auth supplies the user ID the rate
	// limiter keys on, and the limiter runs before the pool so a throttled
	// user never holds a slot. The cost is that a 503 from a full pool still
	// counts against the user's budget (httprate cannot refund a request);
	// that is deliberate, since a client retrying into a saturated pool is
	// still load, and it is pinned by
	// TestGradingLimits_PoolRejectionsCountAgainstUserBudget.
	gradingGuards := []authFactory{
		auth,
		middleware.PerUserRateLimit(limits.RequestsPerWindow, limits.Window),
		middleware.MaxInFlight(limits.MaxInFlight),
	}

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID: "list-problems",
		Method:      http.MethodGet,
		Path:        "/problems",
		Summary:     "List problems",
		Description: "Returns one page of problems, optionally filtered by difficulty and domain.",
		Tags:        []string{"problems"},
		Errors:      []int{http.StatusUnauthorized},
	}, auth), ListProblemsHandler(d.ListProblems))

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID: "get-problem",
		Method:      http.MethodGet,
		Path:        "/problems/{id}",
		Summary:     "Get a problem",
		Description: "Returns a problem's candidate-visible files (starter, spec and test files). Reference-solution source files are never included.",
		Tags:        []string{"problems"},
		Errors:      []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict},
	}, auth), GetProblemHandler(d.GetProblem))

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID: "list-submission-history",
		Method:      http.MethodGet,
		Path:        "/problems/{id}/submissions",
		Summary:     "List submission history",
		Description: "Returns the current user's attempts for one problem, newest first, without submitted files or detailed grading results.",
		Tags:        []string{"submissions"},
		Errors:      []int{http.StatusUnauthorized, http.StatusNotFound},
	}, auth), ListSubmissionHistoryHandler(d.ListSubmissionHistory))

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID:   "create-submission",
		Method:        http.MethodPost,
		Path:          "/submissions",
		Summary:       "Submit a solution",
		Description:   "Grades the submitted files against the problem's canonical tests and stores the attempt.",
		Tags:          []string{"submissions"},
		DefaultStatus: http.StatusCreated,
		MaxBodyBytes:  maxGradingBodyBytes,
		Errors: []int{
			http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusRequestEntityTooLarge,
			http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable,
		},
	}, gradingGuards...), CreateSubmissionHandler(d.CreateSubmission))

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID:  "run-tests",
		Method:       http.MethodPost,
		Path:         "/runs",
		Summary:      "Run tests",
		Description:  "Grades the submitted files against the problem's canonical tests without persisting the attempt. Use this while iterating; use create-submission to finalize.",
		Tags:         []string{"submissions"},
		MaxBodyBytes: maxGradingBodyBytes,
		Errors: []int{
			http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusRequestEntityTooLarge,
			http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable,
		},
	}, gradingGuards...), RunTestsHandler(d.RunTests))

	// Own limiter: bug reports must not eat the grading budget, and vice versa.
	bugReportGuards := []authFactory{
		auth,
		middleware.PerUserRateLimit(bugReportsPerWindow, bugReportWindow),
		middleware.MaxBodyBytes(maxBugReportBodyBytes),
	}

	huma.Register(api, middleware.Secure(api, huma.Operation{
		OperationID:     "report-bug",
		Method:          http.MethodPost,
		Path:            "/bug-reports",
		Summary:         "Report a bug",
		Description:     "Stores a bug report with an optional screenshot. Sent as multipart/form-data.",
		Tags:            []string{"bug-reports"},
		DefaultStatus:   http.StatusCreated,
		BodyReadTimeout: bugReportReadTimeout,
		Errors: []int{
			http.StatusBadRequest, http.StatusUnauthorized, http.StatusRequestEntityTooLarge,
			http.StatusUnprocessableEntity, http.StatusTooManyRequests,
		},
	}, bugReportGuards...), ReportBugHandler(d.ReportBug))
	// Huma marks every decoded multipart body optional, but title and message
	// are required, so say so in the contract.
	api.OpenAPI().Paths["/bug-reports"].Post.RequestBody.Required = true
}
