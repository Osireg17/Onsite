package logging

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCorrelateHTTPGeneratesAndExposesOneUUID(t *testing.T) {
	var contextID string
	h := CorrelateHTTP(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		contextID = CorrelationID(r.Context())
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if contextID == "" {
		t.Fatal("request context did not contain a correlation ID")
	}
	if rec.Header().Get(CorrelationIDHeader) != contextID {
		t.Fatalf("response ID = %q, context ID = %q", rec.Header().Get(CorrelationIDHeader), contextID)
	}
}
