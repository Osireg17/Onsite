package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/generator"
)

func stubStarter(result generator.StartResult, err error) runStarter {
	return func(context.Context) (generator.StartResult, error) { return result, err }
}

func TestStartGenerationHandler_202WithNewRun(t *testing.T) {
	id := uuid.New()
	api := newTestAPI(t, Deps{StartRun: stubStarter(generator.StartResult{RunID: id, Status: generator.RunStatusQueued}, nil)})

	w := api.Post("/generate")

	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", w.Code, w.Body.String())
	}
	var body StartGenerationResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body.ID != id || body.Status != "queued" {
		t.Errorf("expected queued run %s, got %+v", id, body)
	}
}

func TestStartGenerationHandler_409WhenRunAlreadyActive(t *testing.T) {
	api := newTestAPI(t, Deps{StartRun: stubStarter(generator.StartResult{RunID: uuid.New(), Status: generator.RunStatusRunning, AlreadyActive: true}, nil)})

	w := api.Post("/generate")

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestStartGenerationHandler_409WhenFinalizingRunHasNoID(t *testing.T) {
	api := newTestAPI(t, Deps{StartRun: stubStarter(generator.StartResult{AlreadyActive: true}, nil)})

	if w := api.Post("/generate"); w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestStartGenerationHandler_500OnUpstreamError(t *testing.T) {
	upstream := fmt.Errorf("%w: dial tcp onsite-82f2.railway.internal:3001: connection refused", generator.ErrUpstream)
	api := newTestAPI(t, Deps{StartRun: stubStarter(generator.StartResult{}, upstream)})

	w := api.Post("/generate")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Server Error") {
		t.Errorf("expected generic Server Error message, got %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "railway.internal") {
		t.Error("internal addresses must not leak to the caller")
	}
}
