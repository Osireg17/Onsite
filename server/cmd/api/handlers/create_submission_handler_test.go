package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
)

const jsonContentType = "Content-Type: application/json"

func stubCreator(sub *submissions.Submission, err error) submissionCreator {
	return func(_ context.Context, _ string, _ uuid.UUID, _ []submissions.CandidateFile) (*submissions.Submission, error) {
		return sub, err
	}
}

func validBody(problemID uuid.UUID) CreateSubmissionRequest {
	return CreateSubmissionRequest{ProblemID: problemID, Files: []SubmissionFile{{Path: "main.py", Content: "code"}}}
}

func TestCreateSubmissionHandler_201OnSuccess(t *testing.T) {
	problemID := uuid.New()
	subID := uuid.New()
	sub := &submissions.Submission{
		ID:        subID,
		ProblemID: problemID,
		Result: submissions.GradeResult{
			Status:            "accepted",
			StatusDescription: "Accepted",
			Passed:            true,
			Cases:             []submissions.TestCaseResult{{TestID: "test_main.py::test_add", Path: "test_main.py", Name: "test_add", Passed: true}},
		},
		CreatedAt: time.Now(),
	}

	var gotUserID string
	var gotFiles []submissions.CandidateFile
	creator := func(_ context.Context, userID string, _ uuid.UUID, files []submissions.CandidateFile) (*submissions.Submission, error) {
		gotUserID, gotFiles = userID, files
		return sub, nil
	}
	api := newTestAPI(t, Deps{CreateSubmission: creator})

	w := api.Post("/submissions", validBody(problemID))

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var resp CreateSubmissionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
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
	if gotUserID != "user_123" {
		t.Errorf("expected creator called as user_123, got %q", gotUserID)
	}
	if len(gotFiles) != 1 || gotFiles[0].Path != "main.py" || gotFiles[0].Content != "code" {
		t.Errorf("unexpected files passed to creator: %+v", gotFiles)
	}
}

func TestCreateSubmissionHandler_201NilCasesIsArrayNotNull(t *testing.T) {
	sub := &submissions.Submission{
		ID:        uuid.New(),
		ProblemID: uuid.New(),
		Result:    submissions.GradeResult{Status: "runner_error", StatusDescription: "Runner error"},
		CreatedAt: time.Now(),
	}
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(sub, nil)})

	w := api.Post("/submissions", validBody(sub.ProblemID))

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["cases"]) != "[]" {
		t.Errorf("expected cases=[], got %s", raw["cases"])
	}
}

func TestCreateSubmissionHandler_401WithoutAuthContext(t *testing.T) {
	api := newTestAPIWithAuth(t, Deps{CreateSubmission: stubCreator(nil, nil)}, noClaimsAuth)

	w := api.Post("/submissions", validBody(uuid.New()))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_400OnMalformedJSON(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, nil)})

	w := api.Post("/submissions", jsonContentType, strings.NewReader("not json"))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_422OnMissingRequiredFields(t *testing.T) {
	for name, body := range map[string]string{
		"missing problem_id": `{"files":[]}`,
		"missing files":      `{"problem_id":"` + uuid.NewString() + `"}`,
		"non-uuid problem":   `{"problem_id":"nope","files":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, nil)})

			w := api.Post("/submissions", jsonContentType, strings.NewReader(body))

			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestCreateSubmissionHandler_400OnNilProblemID(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, nil)})

	w := api.Post("/submissions", validBody(uuid.Nil))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_404OnProblemNotFound(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, problems.ErrNotFound)})

	w := api.Post("/submissions", validBody(uuid.New()))

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_400OnInvalidFile(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, submissions.ErrInvalidFile)})

	w := api.Post("/submissions", validBody(uuid.New()))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_502OnGradingUnavailable(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, submissions.ErrGradingUnavailable)})

	w := api.Post("/submissions", validBody(uuid.New()))

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", w.Code)
	}
}

func TestCreateSubmissionHandler_502OnGradingTimeout(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, submissions.ErrGradingTimedOut)})

	w := api.Post("/submissions", validBody(uuid.New()))

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "tests took too long to run") {
		t.Fatalf("expected timeout detail, got %s", w.Body.String())
	}
}

func TestCreateSubmissionHandler_500OnGenericError(t *testing.T) {
	api := newTestAPI(t, Deps{CreateSubmission: stubCreator(nil, errors.New("db down"))})

	w := api.Post("/submissions", validBody(uuid.New()))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "db down") {
		t.Error("internal error details must not leak to the client")
	}
}
