package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
)

// withUserID attaches Clerk session claims to the request context, the way
// authMiddleware.RequireAuth does for a real request.
func withUserID(r *http.Request, userID string) *http.Request {
	claims := &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: userID}}
	return r.WithContext(clerk.ContextWithSessionClaims(r.Context(), claims))
}

func stubCreator(sub *submissions.Submission, err error) submissionCreator {
	return func(_ context.Context, _ string, _ uuid.UUID, _ []submissions.CandidateFile) (*submissions.Submission, error) {
		return sub, err
	}
}

func newSubmissionRequest(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/submissions", bytes.NewBufferString(body))
}

func TestCreateSubmissionHandler_201OnSuccess(t *testing.T) {
	problemID := uuid.New()
	subID := uuid.New()
	now := time.Now()
	sub := &submissions.Submission{
		ID:        subID,
		ProblemID: problemID,
		Result: submissions.GradeResult{
			Status:            "accepted",
			StatusDescription: "Accepted",
			Passed:            true,
			Cases:             []submissions.TestCaseResult{{TestID: "test_main.py::test_add", Path: "test_main.py", Name: "test_add", Passed: true}},
		},
		CreatedAt: now,
	}
	handler := CreateSubmissionHandler(stubCreator(sub, nil))

	body := `{"problem_id":"` + problemID.String() + `","files":[{"path":"main.py","content":"code"}]}`
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(body), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var resp createSubmissionResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.ID != subID {
		t.Errorf("expected id=%s, got %s", subID, resp.ID)
	}
	if !resp.Passed {
		t.Error("expected passed=true")
	}
	if len(resp.Cases) != 1 {
		t.Errorf("expected 1 case, got %d", len(resp.Cases))
	}
}

func TestCreateSubmissionHandler_401WithoutAuthContext(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, nil))

	w := httptest.NewRecorder()
	r := newSubmissionRequest(`{"problem_id":"` + uuid.New().String() + `"}`)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_400OnMalformedJSON(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, nil))

	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(`not json`), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_400OnMissingProblemID(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, nil))

	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(`{"files":[]}`), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_404OnProblemNotFound(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, problems.ErrNotFound))

	body := `{"problem_id":"` + uuid.New().String() + `"}`
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(body), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_400OnInvalidFile(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, submissions.ErrInvalidFile))

	body := `{"problem_id":"` + uuid.New().String() + `"}`
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(body), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_502OnGradingUnavailable(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, submissions.ErrGradingUnavailable))

	body := `{"problem_id":"` + uuid.New().String() + `"}`
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(body), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_500OnGenericError(t *testing.T) {
	handler := CreateSubmissionHandler(stubCreator(nil, errors.New("db down")))

	body := `{"problem_id":"` + uuid.New().String() + `"}`
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionRequest(body), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "db down") {
		t.Error("internal error details must not leak to the client")
	}
}
