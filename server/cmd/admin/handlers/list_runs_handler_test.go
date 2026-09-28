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
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/generator"
	"github.com/osiobomighie/onsite/server/internal/qa"
)

func capturingRunLister(limit, offset *int) runLister {
	return func(_ context.Context, l, o int) ([]generator.Run, int, error) {
		*limit, *offset = l, o
		return []generator.Run{}, 0, nil
	}
}

func TestListRunsHandler_DefaultsAndPagination(t *testing.T) {
	var limit, offset int
	api := newTestAPI(t, Deps{ListRuns: capturingRunLister(&limit, &offset)})

	if w := api.Get("/runs"); w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if limit != 20 || offset != 0 {
		t.Errorf("expected defaults limit=20 offset=0, got limit=%d offset=%d", limit, offset)
	}

	if w := api.Get("/runs?limit=100&offset=200"); w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if limit != 100 || offset != 200 {
		t.Errorf("expected limit=100 offset=200, got limit=%d offset=%d", limit, offset)
	}
}

func TestListRunsHandler_RejectsOutOfRangePagination(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=101", "limit=-1", "offset=-1", "offset=abc"} {
		t.Run(query, func(t *testing.T) {
			var limit, offset int
			api := newTestAPI(t, Deps{ListRuns: capturingRunLister(&limit, &offset)})

			if w := api.Get("/runs?" + query); w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d", w.Code)
			}
			if limit != 0 {
				t.Error("lister must not run for invalid input")
			}
		})
	}
}

func TestListRunsHandler_MapsRejectedRun(t *testing.T) {
	runID, corrID := uuid.New(), uuid.New()
	created := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	started := created.Add(time.Second)
	finished := created.Add(time.Minute)
	api := newTestAPI(t, Deps{ListRuns: func(context.Context, int, int) ([]generator.Run, int, error) {
		return []generator.Run{{
			ID: runID, CorrelationID: corrID, Status: generator.RunStatusRejected,
			Seed:         &generator.Seed{Domain: "fintech", TaskTypes: "bug_fix", Difficulty: generation.Difficulty("hard")},
			QAReasons:    []string{"reference failed test_x"},
			QACategories: []qa.Category{"reference"},
			CreatedAt:    created, StartedAt: &started, FinishedAt: &finished,
		}}, 7, nil
	}})

	w := api.Get("/runs")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data  []map[string]any `json:"data"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body.Total != 7 || len(body.Data) != 1 {
		t.Fatalf("unexpected envelope: %+v", body)
	}
	row := body.Data[0]
	if row["id"] != runID.String() || row["correlation_id"] != corrID.String() || row["status"] != "rejected" {
		t.Errorf("unexpected identity/status: %v", row)
	}
	if row["domain"] != "fintech" || row["task_types"] != "bug_fix" || row["difficulty"] != "hard" {
		t.Errorf("unexpected seed: %v", row)
	}
	if reasons, _ := row["qa_reasons"].([]any); len(reasons) != 1 || reasons[0] != "reference failed test_x" {
		t.Errorf("unexpected qa_reasons: %v", row["qa_reasons"])
	}
	if cats, _ := row["qa_categories"].([]any); len(cats) != 1 || cats[0] != "reference" {
		t.Errorf("unexpected qa_categories: %v", row["qa_categories"])
	}
	if _, has := row["problem_id"]; has {
		t.Error("rejected run must not carry a problem_id")
	}
}

func TestListRunsHandler_QueuedRunWithoutSeedOrTimestamps(t *testing.T) {
	api := newTestAPI(t, Deps{ListRuns: func(context.Context, int, int) ([]generator.Run, int, error) {
		return []generator.Run{{ID: uuid.New(), CorrelationID: uuid.New(), Status: generator.RunStatusQueued, CreatedAt: time.Now()}}, 1, nil
	}})

	w := api.Get("/runs")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	row := body.Data[0]
	for _, absent := range []string{"domain", "task_types", "difficulty", "failure", "problem_id", "started_at", "finished_at"} {
		if _, has := row[absent]; has {
			t.Errorf("queued run should omit %q, got %v", absent, row[absent])
		}
	}
	// Lists must serialize as [] rather than null so the web client can map
	// over them unconditionally.
	if reasons, ok := row["qa_reasons"].([]any); !ok || len(reasons) != 0 {
		t.Errorf("expected qa_reasons [], got %v", row["qa_reasons"])
	}
	if cats, ok := row["qa_categories"].([]any); !ok || len(cats) != 0 {
		t.Errorf("expected qa_categories [], got %v", row["qa_categories"])
	}
}

func TestListRunsHandler_FailedRunExposesFailureAndSucceededExposesProblem(t *testing.T) {
	problemID := uuid.New()
	failure := "pipeline timed out"
	api := newTestAPI(t, Deps{ListRuns: func(context.Context, int, int) ([]generator.Run, int, error) {
		return []generator.Run{
			{ID: uuid.New(), CorrelationID: uuid.New(), Status: generator.RunStatusFailed, Failure: &failure, CreatedAt: time.Now()},
			{ID: uuid.New(), CorrelationID: uuid.New(), Status: generator.RunStatusSucceeded, ProblemID: &problemID, CreatedAt: time.Now()},
		}, 2, nil
	}})

	w := api.Get("/runs")

	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body.Data[0]["failure"] != failure {
		t.Errorf("expected failure %q, got %v", failure, body.Data[0]["failure"])
	}
	if body.Data[1]["problem_id"] != problemID.String() {
		t.Errorf("expected problem_id %s, got %v", problemID, body.Data[1]["problem_id"])
	}
}

func TestListRunsHandler_EmptyHistoryReturnsEmptyArray(t *testing.T) {
	api := newTestAPI(t, Deps{ListRuns: func(context.Context, int, int) ([]generator.Run, int, error) {
		return nil, 0, nil
	}})

	w := api.Get("/runs")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"data":[]`) {
		t.Errorf("expected data to be [], got %s", w.Body.String())
	}
}

func TestListRunsHandler_500OnStoreError(t *testing.T) {
	api := newTestAPI(t, Deps{ListRuns: func(context.Context, int, int) ([]generator.Run, int, error) {
		return nil, 0, errors.New("connection refused: db.internal:5432")
	}})

	w := api.Get("/runs")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Server Error") || strings.Contains(w.Body.String(), "db.internal") {
		t.Errorf("expected generic Server Error without internals, got %s", w.Body.String())
	}
}
