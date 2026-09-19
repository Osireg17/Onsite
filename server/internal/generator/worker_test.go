package generator

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestWorkerLogContextIncludesRunAndCorrelationIDs(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	previous := zap.L()
	zap.ReplaceGlobals(zap.New(core))
	defer zap.ReplaceGlobals(previous)

	args := GenerateJobArgs{RunID: uuid.New(), CorrelationID: uuid.New()}
	ctx, logger := workerLogContext(context.Background(), args)
	logger.Info("sampled seed")
	logging.FromContext(ctx).Info("downstream stage")

	entries := logs.All()
	if len(entries) != 2 {
		t.Fatalf("log entries = %d, want 2", len(entries))
	}
	for _, entry := range entries {
		fields := entry.ContextMap()
		if fields["run_id"] != args.RunID.String() {
			t.Errorf("run_id = %q, want %q", fields["run_id"], args.RunID)
		}
		if fields["correlation_id"] != args.CorrelationID.String() {
			t.Errorf("correlation_id = %q, want %q", fields["correlation_id"], args.CorrelationID)
		}
	}
}
