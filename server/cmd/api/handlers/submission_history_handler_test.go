package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
)

// --- ListSubmissionHistoryHandler ---

func stubHistoryLister(items []submissions.HistoryItem, total int, err error) submissionHistoryLister {
	return func(_ context.Context, _ string, _ uuid.UUID, _, _ int) ([]submissions.HistoryItem, int, error) {
		return items, total, err
	}
}

func newSubmissionHistoryRequest(problemID uuid.UUID, query string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/problems/"+problemID.String()+"/submissions"+query, nil)
	return withChiID(r, problemID.String())
}

func TestParseSubmissionHistoryParams_Defaults(t *testing.T) {
	params, err := parseSubmissionHistoryParams(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != 20 || params.Offset != 0 {
		t.Fatalf("expected limit=20 and offset=0, got %+v", params)
	}
}

func TestParseSubmissionHistoryParams_ValidValues(t *testing.T) {
	params, err := parseSubmissionHistoryParams(httptest.NewRequest(http.MethodGet, "/?limit=100&offset=25", nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != 100 || params.Offset != 25 {
		t.Fatalf("expected limit=100 and offset=25, got %+v", params)
	}
}

func TestParseSubmissionHistoryParams_InvalidValues(t *testing.T) {
	for _, query := range []string{
		"?limit=0",
		"?limit=101",
		"?limit=invalid",
		"?offset=-1",
		"?offset=invalid",
	} {
		t.Run(query, func(t *testing.T) {
			_, err := parseSubmissionHistoryParams(httptest.NewRequest(http.MethodGet, "/"+query, nil))
			if err == nil {
				t.Fatalf("expected an error for %q", query)
			}
		})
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
	handler := ListSubmissionHistoryHandler(lister)

	w := httptest.NewRecorder()
	r := withUserID(newSubmissionHistoryRequest(problemID, "?limit=1&offset=2"), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if gotUserID != "user_123" || gotProblemID != problemID || gotLimit != 1 || gotOffset != 2 {
		t.Errorf("unexpected lister arguments: user=%q problem=%s limit=%d offset=%d", gotUserID, gotProblemID, gotLimit, gotOffset)
	}

	var resp listSubmissionHistoryResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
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
	problemID := uuid.New()
	handler := ListSubmissionHistoryHandler(stubHistoryLister(nil, 0, nil))

	w := httptest.NewRecorder()
	r := withUserID(newSubmissionHistoryRequest(problemID, ""), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(w.Body).Decode(&raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["data"]) != "[]" {
		t.Errorf("expected data=[], got %s", raw["data"])
	}
}

func TestListSubmissionHistoryHandler_401WithoutAuthContext(t *testing.T) {
	handler := ListSubmissionHistoryHandler(stubHistoryLister(nil, 0, nil))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, newSubmissionHistoryRequest(uuid.New(), ""))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_400OnBadProblemID(t *testing.T) {
	handler := ListSubmissionHistoryHandler(stubHistoryLister(nil, 0, nil))
	r := withChiID(httptest.NewRequest(http.MethodGet, "/problems/not-a-uuid/submissions", nil), "not-a-uuid")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, withUserID(r, "user_123"))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_400OnBadPagination(t *testing.T) {
	handler := ListSubmissionHistoryHandler(stubHistoryLister(nil, 0, nil))
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionHistoryRequest(uuid.New(), "?limit=0"), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_404OnProblemNotFound(t *testing.T) {
	handler := ListSubmissionHistoryHandler(stubHistoryLister(nil, 0, problems.ErrNotFound))
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionHistoryRequest(uuid.New(), ""), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestListSubmissionHistoryHandler_500OnRepositoryError(t *testing.T) {
	handler := ListSubmissionHistoryHandler(stubHistoryLister(nil, 0, errors.New("db down")))
	w := httptest.NewRecorder()
	r := withUserID(newSubmissionHistoryRequest(uuid.New(), ""), "user_123")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "db down") {
		t.Error("internal error details must not leak to the client")
	}
}
