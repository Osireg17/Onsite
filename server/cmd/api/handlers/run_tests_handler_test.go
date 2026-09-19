package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
)

func stubRunner(result *submissions.GradeResult, err error) runner {
	return func(_ context.Context, _ uuid.UUID, _ []submissions.CandidateFile) (*submissions.GradeResult, error) {
		return result, err
	}
}

func validRunBody(problemID uuid.UUID) RunTestsRequest {
	return RunTestsRequest{ProblemID: problemID, Files: []SubmissionFile{{Path: "main.py", Content: "code"}}}
}

func TestRunTestsHandler_200OnSuccess(t *testing.T) {
	problemID := uuid.New()
	result := &submissions.GradeResult{
		Status:            "accepted",
		StatusDescription: "Accepted",
		Passed:            false,
		Cases:             []submissions.TestCaseResult{{TestID: "test_main.py::test_add", Path: "test_main.py", Name: "test_add", Passed: false}},
	}

	var gotProblemID uuid.UUID
	var gotFiles []submissions.CandidateFile
	run := func(_ context.Context, problemID uuid.UUID, files []submissions.CandidateFile) (*submissions.GradeResult, error) {
		gotProblemID, gotFiles = problemID, files
		return result, nil
	}
	api := newTestAPI(t, Deps{RunTests: run})

	w := api.Post("/runs", validRunBody(problemID))

	// A run creates nothing, so it is a plain 200 rather than the 201 a
	// submission returns.
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp RunTestsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Passed {
		t.Error("expected passed=false")
	}
	if len(resp.Cases) != 1 {
		t.Errorf("expected 1 case, got %d", len(resp.Cases))
	}
	if gotProblemID != problemID {
		t.Errorf("expected runner called with problem %s, got %s", problemID, gotProblemID)
	}
	if len(gotFiles) != 1 || gotFiles[0].Path != "main.py" || gotFiles[0].Content != "code" {
		t.Errorf("unexpected files passed to runner: %+v", gotFiles)
	}
}

func TestRunTestsHandler_200NilCasesIsArrayNotNull(t *testing.T) {
	result := &submissions.GradeResult{Status: "runner_error", StatusDescription: "Runner error"}
	api := newTestAPI(t, Deps{RunTests: stubRunner(result, nil)})

	w := api.Post("/runs", validRunBody(uuid.New()))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["cases"]) != "[]" {
		t.Errorf("expected cases=[], got %s", raw["cases"])
	}
	// A run persists nothing, so it must never echo a submission id.
	if _, ok := raw["id"]; ok {
		t.Error("run response must not include an id")
	}
}

func TestRunTestsHandler_400OnNilProblemID(t *testing.T) {
	api := newTestAPI(t, Deps{RunTests: stubRunner(nil, nil)})

	w := api.Post("/runs", validRunBody(uuid.Nil))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestRunTestsHandler_422OnMissingRequiredFields(t *testing.T) {
	for name, body := range map[string]string{
		"missing problem_id": `{"files":[]}`,
		"missing files":      `{"problem_id":"` + uuid.NewString() + `"}`,
		"non-uuid problem":   `{"problem_id":"nope","files":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t, Deps{RunTests: stubRunner(nil, nil)})

			w := api.Post("/runs", jsonContentType, strings.NewReader(body))

			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// ErrGradingTimedOut unwraps to ErrGradingUnavailable, so a status-code-only
// assertion cannot tell the two apart. Pin the message to keep the timeout
// case ahead of the generic one in the switch.
func TestRunTestsHandler_502OnGradingTimeout(t *testing.T) {
	api := newTestAPI(t, Deps{RunTests: stubRunner(nil, submissions.ErrGradingTimedOut)})

	w := api.Post("/runs", validRunBody(uuid.New()))

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "tests took too long to run") {
		t.Fatalf("expected timeout detail, got %s", w.Body.String())
	}
}

func TestRunTestsHandler_ErrorMapping(t *testing.T) {
	cases := map[string]struct {
		err  error
		want int
	}{
		"not found":      {problems.ErrNotFound, http.StatusNotFound},
		"invalid file":   {submissions.ErrInvalidFile, http.StatusBadRequest},
		"grading down":   {submissions.ErrGradingUnavailable, http.StatusBadGateway},
		"generic is 500": {errors.New("db down"), http.StatusInternalServerError},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t, Deps{RunTests: stubRunner(nil, tc.err)})

			w := api.Post("/runs", validRunBody(uuid.New()))

			if w.Code != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, w.Code)
			}
			if tc.want == http.StatusInternalServerError && strings.Contains(w.Body.String(), "db down") {
				t.Error("internal error details must not leak to the client")
			}
		})
	}
}
