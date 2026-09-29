package handlers

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/submissions"
)

// headerAuth stands in for RequireAuth, taking the user ID from X-Test-User so
// one test can act as several users.
func headerAuth(huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		claims := &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: ctx.Header("X-Test-User")}}
		next(huma.WithContext(ctx, clerk.ContextWithSessionClaims(ctx.Context(), claims)))
	}
}

func okSubmission(problemID uuid.UUID) *submissions.Submission {
	return &submissions.Submission{ID: uuid.New(), ProblemID: problemID, CreatedAt: time.Now()}
}

func okRun() *submissions.GradeResult {
	return &submissions.GradeResult{Status: "accepted", StatusDescription: "Accepted"}
}

func oversizeBody(problemID uuid.UUID) *strings.Reader {
	content := strings.Repeat("a", maxGradingBodyBytes)
	return strings.NewReader(`{"problem_id":"` + problemID.String() + `","files":[{"path":"main.py","content":"` + content + `"}]}`)
}

func TestCreateSubmissionHandler_413OnBodyOverCap(t *testing.T) {
	called := false
	creator := func(context.Context, string, uuid.UUID, []submissions.CandidateFile) (*submissions.Submission, error) {
		called = true
		return nil, nil
	}
	api := newTestAPI(t, Deps{CreateSubmission: creator})

	w := api.Post("/submissions", jsonContentType, oversizeBody(uuid.New()))

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", w.Code)
	}
	if called {
		t.Error("creator must not run for an oversize body")
	}
}

func TestRunTestsHandler_413OnBodyOverCap(t *testing.T) {
	called := false
	run := func(context.Context, uuid.UUID, []submissions.CandidateFile) (*submissions.GradeResult, error) {
		called = true
		return nil, nil
	}
	api := newTestAPI(t, Deps{RunTests: run})

	w := api.Post("/runs", jsonContentType, oversizeBody(uuid.New()))

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", w.Code)
	}
	if called {
		t.Error("runner must not run for an oversize body")
	}
}

func TestCreateSubmissionHandler_RateLimitedAfterBudget(t *testing.T) {
	problemID := uuid.New()
	api := newTestAPIWithLimits(t, Deps{CreateSubmission: stubCreator(okSubmission(problemID), nil)}, fakeAuth("user_123"), DefaultGradingLimits)

	var created, limited int
	for range 50 {
		switch w := api.Post("/submissions", validBody(problemID)); w.Code {
		case http.StatusCreated:
			created++
		case http.StatusTooManyRequests:
			limited++
			if w.Header().Get("Retry-After") == "" {
				t.Error("429 must carry Retry-After")
			}
		default:
			t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
		}
	}

	if created != DefaultGradingLimits.RequestsPerWindow || limited != 50-DefaultGradingLimits.RequestsPerWindow {
		t.Fatalf("expected %d×201 then %d×429, got %d×201 and %d×429",
			DefaultGradingLimits.RequestsPerWindow, 50-DefaultGradingLimits.RequestsPerWindow, created, limited)
	}
}

func TestGradingRateLimit_IsPerUser(t *testing.T) {
	problemID := uuid.New()
	limits := GradingLimits{RequestsPerWindow: 1, Window: time.Minute, MaxInFlight: 10}
	api := newTestAPIWithLimits(t, Deps{CreateSubmission: stubCreator(okSubmission(problemID), nil)}, headerAuth, limits)

	if w := api.Post("/submissions", "X-Test-User: user_a", validBody(problemID)); w.Code != http.StatusCreated {
		t.Fatalf("user_a first request: expected 201, got %d", w.Code)
	}
	if w := api.Post("/submissions", "X-Test-User: user_a", validBody(problemID)); w.Code != http.StatusTooManyRequests {
		t.Fatalf("user_a second request: expected 429, got %d", w.Code)
	}
	if w := api.Post("/submissions", "X-Test-User: user_b", validBody(problemID)); w.Code != http.StatusCreated {
		t.Fatalf("user_b must not be affected by user_a's limit, got %d", w.Code)
	}
}

func TestGradingRateLimit_SharedAcrossSubmissionsAndRuns(t *testing.T) {
	problemID := uuid.New()
	limits := GradingLimits{RequestsPerWindow: 1, Window: time.Minute, MaxInFlight: 10}
	api := newTestAPIWithLimits(t, Deps{
		CreateSubmission: stubCreator(okSubmission(problemID), nil),
		RunTests:         stubRunner(okRun(), nil),
	}, fakeAuth("user_123"), limits)

	if w := api.Post("/runs", validRunBody(problemID)); w.Code != http.StatusOK {
		t.Fatalf("run: expected 200, got %d", w.Code)
	}
	if w := api.Post("/submissions", validBody(problemID)); w.Code != http.StatusTooManyRequests {
		t.Fatalf("submission after run: expected 429 from the shared budget, got %d", w.Code)
	}
}

func TestGradingInFlightCap_RejectsThenRecovers(t *testing.T) {
	problemID := uuid.New()
	started := make(chan struct{})
	release := make(chan struct{})
	creator := func(context.Context, string, uuid.UUID, []submissions.CandidateFile) (*submissions.Submission, error) {
		started <- struct{}{}
		<-release
		return okSubmission(problemID), nil
	}
	limits := GradingLimits{RequestsPerWindow: 1_000, Window: time.Minute, MaxInFlight: 1}
	api := newTestAPIWithLimits(t, Deps{CreateSubmission: creator, RunTests: stubRunner(okRun(), nil)}, fakeAuth("user_123"), limits)

	var wg sync.WaitGroup
	wg.Add(1)
	firstCode := 0
	go func() {
		defer wg.Done()
		firstCode = api.Post("/submissions", validBody(problemID)).Code
	}()
	<-started

	w := api.Post("/runs", validRunBody(problemID))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 while the only slot is held, got %d", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("503 must carry Retry-After")
	}

	close(release)
	wg.Wait()
	if firstCode != http.StatusCreated {
		t.Fatalf("held request: expected 201, got %d", firstCode)
	}
	if w := api.Post("/runs", validRunBody(problemID)); w.Code != http.StatusOK {
		t.Fatalf("slot must be released after completion, got %d", w.Code)
	}
}

// A request turned away by the full pool has already been counted by the
// rate limiter, which runs first so that throttled users never hold a slot.
// This pins that trade-off: capacity rejections spend the user's budget.
func TestGradingLimits_PoolRejectionsCountAgainstUserBudget(t *testing.T) {
	problemID := uuid.New()
	started := make(chan struct{})
	release := make(chan struct{})
	creator := func(context.Context, string, uuid.UUID, []submissions.CandidateFile) (*submissions.Submission, error) {
		started <- struct{}{}
		<-release
		return okSubmission(problemID), nil
	}
	limits := GradingLimits{RequestsPerWindow: 2, Window: time.Minute, MaxInFlight: 1}
	api := newTestAPIWithLimits(t, Deps{CreateSubmission: creator, RunTests: stubRunner(okRun(), nil)}, fakeAuth("user_123"), limits)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		api.Post("/submissions", validBody(problemID))
	}()
	<-started

	if w := api.Post("/runs", validRunBody(problemID)); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 while the only slot is held, got %d", w.Code)
	}
	close(release)
	wg.Wait()

	if w := api.Post("/runs", validRunBody(problemID)); w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429: the held request and the 503 already used the budget of 2, got %d", w.Code)
	}
}
