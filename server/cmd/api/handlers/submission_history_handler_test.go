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

func stubHistoryLister(items []submissions.HistoryItem, total int, err error) submissionHistoryLister {
	return func(_ context.Context, _ string, _ uuid.UUID, _, _ int) ([]submissions.HistoryItem, int, error) {
		return items, total, err
	}
}

func historyPath(problemID uuid.UUID, query string) string {
	return "/problems/" + problemID.String() + "/submissions" + query
}

func TestListSubmissionHistoryHandler_Defaults(t *testing.T) {
	var gotLimit, gotOffset int
	lister := func(_ context.Context, _ string, _ uuid.UUID, limit, offset int) ([]submissions.HistoryItem, int, error) {
		gotLimit, gotOffset = limit, offset
		return nil, 0, nil
	}
	api := newTestAPI(t, Deps{ListSubmissionHistory: lister})

	w := api.Get(historyPath(uuid.New(), ""))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if gotLimit != 20 || gotOffset != 0 {
		t.Fatalf("expected limit=20 and offset=0, got limit=%d offset=%d", gotLimit, gotOffset)
	}
}

func TestListSubmissionHistoryHandler_BoundaryValuesAccepted(t *testing.T) {
	api := newTestAPI(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, nil)})

	for _, query := range []string{"?limit=1", "?limit=100&offset=25"} {
		if w := api.Get(historyPath(uuid.New(), query)); w.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d", query, w.Code)
		}
	}
}

func TestListSubmissionHistoryHandler_422OnBadPagination(t *testing.T) {
	for _, query := range []string{
		"?limit=0",
		"?limit=101",
		"?limit=invalid",
		"?offset=-1",
		"?offset=invalid",
	} {
		t.Run(query, func(t *testing.T) {
			api := newTestAPI(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, nil)})

			w := api.Get(historyPath(uuid.New(), query))

			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestListSubmissionHistoryHandler_422OnBadProblemID(t *testing.T) {
	api := newTestAPI(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, nil)})

	w := api.Get("/problems/not-a-uuid/submissions")

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_200WithData(t *testing.T) {
	problemID := uuid.New()
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	item := submissions.HistoryItem{ID: uuid.New(), Passed: true, Language: "python", CreatedAt: createdAt}

	var gotUserID string
	var gotProblemID uuid.UUID
	var gotLimit, gotOffset int
	lister := func(_ context.Context, userID string, problemID uuid.UUID, limit, offset int) ([]submissions.HistoryItem, int, error) {
		gotUserID = userID
		gotProblemID = problemID
		gotLimit = limit
		gotOffset = offset
		return []submissions.HistoryItem{item}, 3, nil
	}
	api := newTestAPI(t, Deps{ListSubmissionHistory: lister})

	w := api.Get(historyPath(problemID, "?limit=1&offset=2"))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if gotUserID != "user_123" || gotProblemID != problemID || gotLimit != 1 || gotOffset != 2 {
		t.Errorf("unexpected lister arguments: user=%q problem=%s limit=%d offset=%d", gotUserID, gotProblemID, gotLimit, gotOffset)
	}

	var resp ListSubmissionHistoryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Total != 3 || resp.Limit != 1 || resp.Offset != 2 {
		t.Errorf("unexpected pagination metadata: %+v", resp)
	}
	if len(resp.Data) != 1 || resp.Data[0] != item {
		t.Errorf("unexpected response data: %+v", resp.Data)
	}
}

func TestListSubmissionHistoryHandler_200EmptyDataArray(t *testing.T) {
	api := newTestAPI(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, nil)})

	w := api.Get(historyPath(uuid.New(), ""))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["data"]) != "[]" {
		t.Errorf("expected data=[], got %s", raw["data"])
	}
}

func TestListSubmissionHistoryHandler_401WithoutAuthContext(t *testing.T) {
	api := newTestAPIWithAuth(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, nil)}, noClaimsAuth)

	w := api.Get(historyPath(uuid.New(), ""))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_404OnProblemNotFound(t *testing.T) {
	api := newTestAPI(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, problems.ErrNotFound)})

	w := api.Get(historyPath(uuid.New(), ""))

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_500OnRepositoryError(t *testing.T) {
	api := newTestAPI(t, Deps{ListSubmissionHistory: stubHistoryLister(nil, 0, errors.New("db down"))})

	w := api.Get(historyPath(uuid.New(), ""))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "db down") {
		t.Error("internal error details must not leak to the client")
	}
}
