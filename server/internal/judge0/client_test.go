package judge0

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testLanguageID = 100

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := NewClient(server.URL, "test-api-key")
	client.pollInterval = time.Millisecond
	return client
}

func TestClient_Run_SucceedsAfterPolling(t *testing.T) {
	var pollCount int

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/submissions":
			writeJSON(t, w, createSubmissionResponse{Token: "tok-123"})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/submissions/tok-123"):
			pollCount++
			if pollCount < 3 {
				writeJSON(t, w, submissionResponseFixture(statusProcessing, "Processing", nil, nil, nil))
				return
			}
			stdout := base64.StdEncoding.EncodeToString([]byte("all tests passed"))
			writeJSON(t, w, submissionResponseFixture(3, "Accepted", &stdout, nil, nil))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})

	result, err := client.Run(context.Background(), RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if result.StatusID != 3 || result.StatusDescription != "Accepted" {
		t.Fatalf("unexpected status: %+v", result)
	}
	if result.Stdout != "all tests passed" {
		t.Fatalf("expected decoded stdout, got %q", result.Stdout)
	}
	if pollCount < 3 {
		t.Fatalf("expected polling to occur at least 3 times, got %d", pollCount)
	}
}

func TestClient_Run_ReturnsErrorOnCreateFailure(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid API key"}`))
	})

	_, err := client.Run(context.Background(), RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected error to mention status code, got: %v", err)
	}
}

func TestClient_Run_ReturnsErrorOnMissingToken(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, createSubmissionResponse{Token: ""})
	})

	_, err := client.Run(context.Background(), RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "token") {
		t.Fatalf("expected error to mention missing token, got: %v", err)
	}
}

func TestClient_Run_ReturnsErrorOnInvalidBase64Output(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writeJSON(t, w, createSubmissionResponse{Token: "tok-123"})
			return
		}
		invalid := "not valid base64!!!"
		writeJSON(t, w, submissionResponseFixture(3, "Accepted", &invalid, nil, nil))
	})

	_, err := client.Run(context.Background(), RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "decoding stdout") {
		t.Fatalf("expected error to identify the corrupted field, got: %v", err)
	}
}

func TestClient_Run_ReturnsErrorOnPollFailure(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writeJSON(t, w, createSubmissionResponse{Token: "tok-123"})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("judge0 is down"))
	})

	_, err := client.Run(context.Background(), RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected error to mention status code, got: %v", err)
	}
}

func TestClient_Run_ReturnsCtxErrorOnTimeout(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writeJSON(t, w, createSubmissionResponse{Token: "tok-123"})
			return
		}
		// Always "still processing" — submission never reaches a terminal status.
		writeJSON(t, w, submissionResponseFixture(statusProcessing, "Processing", nil, nil, nil))
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	started := time.Now()
	_, err := client.Run(ctx, RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
		t.Fatalf("expected a deadline-exceeded error, got: %v", err)
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("expected Run to stop promptly when its context expires, took %s", elapsed)
	}
}

func TestClient_PollDelay_UsesCappedExponentialBackoff(t *testing.T) {
	client := NewClient("https://judge0.example", "test-api-key")

	for attempt, want := range map[int]time.Duration{
		1: 500 * time.Millisecond,
		2: time.Second,
		3: 2 * time.Second,
		4: 4 * time.Second,
		5: 5 * time.Second,
		6: 5 * time.Second,
	} {
		if got := client.pollDelay(attempt); got != want {
			t.Errorf("attempt %d: expected delay %s, got %s", attempt, want, got)
		}
	}
}

func TestClient_Run_SendsAuthHeaderSourceCodeAndLimits(t *testing.T) {
	var capturedKey, capturedHost string
	var capturedBody createSubmissionRequest

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			capturedKey = r.Header.Get("x-rapidapi-key")
			capturedHost = r.Header.Get("x-rapidapi-host")
			if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			writeJSON(t, w, createSubmissionResponse{Token: "tok-123"})
			return
		}
		writeJSON(t, w, submissionResponseFixture(3, "Accepted", nil, nil, nil))
	})

	_, err := client.Run(context.Background(), RunRequest{
		LanguageID:         testLanguageID,
		SourceCode:         "print(1)",
		AdditionalFilesZip: []byte("zip-bytes"),
	}, Limits{CPUTimeSeconds: 7.5, MemoryKB: 256000})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if capturedKey != "test-api-key" {
		t.Fatalf("expected x-rapidapi-key header to be sent, got %q", capturedKey)
	}
	if capturedHost == "" {
		t.Fatalf("expected x-rapidapi-host header to be derived from baseURL, got empty")
	}
	if capturedBody.LanguageID != testLanguageID {
		t.Fatalf("expected language_id %d, got %d", testLanguageID, capturedBody.LanguageID)
	}
	if capturedBody.CPUTimeLimit != 7.5 || capturedBody.MemoryLimit != 256000 {
		t.Fatalf("expected limits to be sent as given, got %+v", capturedBody)
	}
	wantSource := base64.StdEncoding.EncodeToString([]byte("print(1)"))
	if capturedBody.SourceCode != wantSource {
		t.Fatalf("expected source_code to be base64-encoded, got %q", capturedBody.SourceCode)
	}
	wantFiles := base64.StdEncoding.EncodeToString([]byte("zip-bytes"))
	if capturedBody.AdditionalFiles != wantFiles {
		t.Fatalf("expected additional_files to be base64-encoded zip bytes")
	}
}

func TestClient_Run_OmitsAdditionalFilesWhenNotProvided(t *testing.T) {
	var capturedBody createSubmissionRequest

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			writeJSON(t, w, createSubmissionResponse{Token: "tok-123"})
			return
		}
		writeJSON(t, w, submissionResponseFixture(3, "Accepted", nil, nil, nil))
	})

	_, err := client.Run(context.Background(), RunRequest{LanguageID: testLanguageID, SourceCode: "print(1)"}, Limits{CPUTimeSeconds: 5, MemoryKB: 128000})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if capturedBody.AdditionalFiles != "" {
		t.Fatalf("expected additional_files to be omitted when no files given, got %q", capturedBody.AdditionalFiles)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("failed to write JSON response: %v", err)
	}
}

func submissionResponseFixture(statusID int, statusDescription string, stdout, stderr, compileOutput *string) submissionResponse {
	var resp submissionResponse
	resp.Status.ID = statusID
	resp.Status.Description = statusDescription
	resp.Stdout = stdout
	resp.Stderr = stderr
	resp.CompileOutput = compileOutput
	return resp
}
