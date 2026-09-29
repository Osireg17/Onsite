package submissions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
)

// newFakeBucket returns a storage.Client backed by an httptest server acting
// as a minimal S3-compatible endpoint over objects: GET serves from the map,
// PUT writes into it, DELETE removes from it. storage.Client uses path-style
// addressing (UsePathStyle: true), so requests look like
// "/{bucket}/{key...}".
func newFakeBucket(t *testing.T, objects map[string][]byte) *storage.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)
		if len(parts) < 2 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		key := parts[1]
		switch r.Method {
		case http.MethodGet:
			content, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(content)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[key] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	client, err := storage.NewClient(context.Background(), server.URL, "us-east-1", "test-bucket", "test-key", "test-secret")
	if err != nil {
		t.Fatalf("building fake storage client: %v", err)
	}
	return client
}

func TestFakeBucket_UploadAndGetObjectRoundTrip(t *testing.T) {
	bucket := newFakeBucket(t, map[string][]byte{})
	ctx := context.Background()

	if err := bucket.Upload(ctx, "some/key.py", []byte("hello")); err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	got, err := bucket.GetObject(ctx, "some/key.py")
	if err != nil {
		t.Fatalf("get object failed: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("expected %q, got %q", "hello", got)
	}
}

func TestSubmissionGradeContext_AddsDeadlineToBackgroundContext(t *testing.T) {
	ctx, cancel := submissionGradeContext(context.Background(), 20*time.Millisecond)
	defer cancel()

	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected a grading deadline")
	}
	if remaining := time.Until(deadline); remaining <= 0 || remaining > 20*time.Millisecond {
		t.Fatalf("expected a deadline within the requested timeout, remaining %s", remaining)
	}

	<-ctx.Done()
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", ctx.Err())
	}
}

func TestGradingDeadlineError_IsUnavailableAndTimedOut(t *testing.T) {
	err := gradingDeadlineError(context.DeadlineExceeded)

	if !errors.Is(err, ErrGradingUnavailable) {
		t.Fatalf("expected ErrGradingUnavailable, got %v", err)
	}
	if !errors.Is(err, ErrGradingTimedOut) {
		t.Fatalf("expected ErrGradingTimedOut, got %v", err)
	}
}

// canonicalManifest is a fixture problem: an editable starter file
// (main.py), an untouched starter file (utils.py), plus source/test/spec
// entries a candidate must never be able to submit against.
var canonicalManifest = []problems.ManifestEntry{
	{Path: "main.py", Role: problems.RoleStarter, ObjectKey: "prob1/starter/main.py"},
	{Path: "utils.py", Role: problems.RoleStarter, ObjectKey: "prob1/starter/utils.py"},
	{Path: "main.py", Role: problems.RoleSource, ObjectKey: "prob1/source/main.py"},
	{Path: "test_main.py", Role: problems.RoleTest, ObjectKey: "prob1/test/test_main.py"},
	{Path: "README.md", Role: problems.RoleSpec, ObjectKey: "prob1/spec/README.md"},
}

// --- ValidateCandidateFiles ---

func TestValidateCandidateFiles_AcceptsFilesAtTheLimits(t *testing.T) {
	files := make([]CandidateFile, MaxFiles)
	for i := range files {
		files[i] = CandidateFile{Path: "main.py", Content: strings.Repeat("a", MaxFileBytes)}
	}

	if err := ValidateCandidateFiles(files); err != nil {
		t.Fatalf("expected files at the limits to pass, got %v", err)
	}
}

func TestValidateCandidateFiles_RejectsTooManyFiles(t *testing.T) {
	files := make([]CandidateFile, MaxFiles+1)

	if err := ValidateCandidateFiles(files); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("expected ErrInvalidFile, got %v", err)
	}
}

func TestValidateCandidateFiles_RejectsOversizeFile(t *testing.T) {
	files := []CandidateFile{{Path: "main.py", Content: strings.Repeat("a", MaxFileBytes+1)}}

	if err := ValidateCandidateFiles(files); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("expected ErrInvalidFile, got %v", err)
	}
}

// --- BuildImplementation ---

func TestBuildImplementation_RejectsPathNotInStarterSet(t *testing.T) {
	for _, path := range []string{"test_main.py", "README.md", "nonexistent.py"} {
		submitted := []CandidateFile{{Path: path, Content: "malicious"}}
		// bucket is nil: rejection must happen before any bucket access.
		_, err := BuildImplementation(context.Background(), nil, canonicalManifest, submitted)
		if !errors.Is(err, ErrInvalidFile) {
			t.Errorf("path %q: expected ErrInvalidFile, got %v", path, err)
		}
	}
}

func TestBuildImplementation_RejectsInvalidPath(t *testing.T) {
	for _, path := range []string{"../escape.py", "/etc/passwd", ""} {
		submitted := []CandidateFile{{Path: path, Content: "x"}}
		_, err := BuildImplementation(context.Background(), nil, canonicalManifest, submitted)
		if !errors.Is(err, ErrInvalidFile) {
			t.Errorf("path %q: expected ErrInvalidFile, got %v", path, err)
		}
	}
}

func TestBuildImplementation_AllStarterFilesSubmitted_NoBucketNeeded(t *testing.T) {
	submitted := []CandidateFile{
		{Path: "main.py", Content: "candidate main"},
		{Path: "utils.py", Content: "candidate utils"},
	}
	// bucket is nil: if this touched the bucket for an "untouched" file, it
	// would nil-pointer-dereference and fail the test immediately.
	files, err := BuildImplementation(context.Background(), nil, canonicalManifest, submitted)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
}

func TestBuildImplementation_FetchesUntouchedStarterFromBucket(t *testing.T) {
	bucket := newFakeBucket(t, map[string][]byte{
		"prob1/starter/utils.py": []byte("canonical utils"),
	})
	submitted := []CandidateFile{{Path: "main.py", Content: "candidate main"}}

	files, err := BuildImplementation(context.Background(), bucket, canonicalManifest, submitted)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	var gotUtils bool
	for _, f := range files {
		if f.Path == "utils.py" {
			gotUtils = true
			if f.Content != "canonical utils" {
				t.Errorf("expected canonical utils.py content, got %q", f.Content)
			}
		}
		if f.Path == "main.py" && f.Content != "candidate main" {
			t.Errorf("expected candidate's main.py content preserved, got %q", f.Content)
		}
	}
	if !gotUtils {
		t.Error("expected utils.py to be present, fetched from the bucket")
	}
}

func TestBuildImplementation_BucketErrorPropagates(t *testing.T) {
	bucket := newFakeBucket(t, map[string][]byte{}) // utils.py absent -> 404
	submitted := []CandidateFile{{Path: "main.py", Content: "candidate main"}}

	_, err := BuildImplementation(context.Background(), bucket, canonicalManifest, submitted)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if errors.Is(err, ErrInvalidFile) {
		t.Error("expected a bucket-read error, not ErrInvalidFile")
	}
}

// --- FetchTestFiles ---

func TestFetchTestFiles_ReturnsOnlyTestRoleFiles(t *testing.T) {
	bucket := newFakeBucket(t, map[string][]byte{
		"prob1/test/test_main.py": []byte("test content"),
	})

	files, err := FetchTestFiles(context.Background(), bucket, canonicalManifest)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 test file, got %d", len(files))
	}
	if files[0].Path != "test_main.py" || files[0].Role != problems.RoleTest {
		t.Errorf("expected test_main.py/test, got %+v", files[0])
	}
	if files[0].Content != "test content" {
		t.Errorf("expected fetched content, got %q", files[0].Content)
	}
}

func TestFetchTestFiles_BucketErrorPropagates(t *testing.T) {
	bucket := newFakeBucket(t, map[string][]byte{}) // test file absent -> 404
	_, err := FetchTestFiles(context.Background(), bucket, canonicalManifest)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

// --- Grade ---

var gradeImplementation = []problems.ProblemFile{{Path: "main.py", Content: "code", Role: problems.RoleStarter}}
var gradeTests = []problems.ProblemFile{{Path: "test_main.py", Content: "tests", Role: problems.RoleTest}}

func newFakeJudge0(t *testing.T, statusID int, statusDescription, stdout string) *judge0.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{"id": statusID, "description": statusDescription},
			"stdout": base64.StdEncoding.EncodeToString([]byte(stdout)),
		})
	}))
	t.Cleanup(server.Close)
	return judge0.NewClient(server.URL, "test-key")
}

func TestGrade_AcceptedAllPass(t *testing.T) {
	client := newFakeJudge0(t, 3, "Accepted", "PASS test_main.py::test_add\nPASS test_main.py::test_sub\n")

	result, err := Grade(context.Background(), client, gradeImplementation, gradeTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Status != statusAccepted {
		t.Errorf("expected status %q, got %q", statusAccepted, result.Status)
	}
	if !result.Passed {
		t.Error("expected Passed=true")
	}
	if len(result.Cases) != 2 {
		t.Fatalf("expected 2 cases, got %d", len(result.Cases))
	}
}

func TestGrade_AcceptedSomeFail(t *testing.T) {
	client := newFakeJudge0(t, 3, "Accepted", "PASS test_main.py::test_add\nFAIL test_main.py::test_sub\n")

	result, err := Grade(context.Background(), client, gradeImplementation, gradeTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Error("expected Passed=false when any case fails")
	}
	if len(result.Cases) != 2 {
		t.Fatalf("expected 2 cases, got %d", len(result.Cases))
	}
}

func TestGrade_NonAcceptedIsNotAnErrorAndIsPersistable(t *testing.T) {
	// The candidate's code timed out — a legitimate graded outcome, not an
	// infra failure. Grade must return a GradeResult, not an error, so the
	// caller (Submit) still writes a submissions row.
	client := newFakeJudge0(t, 5, "Time Limit Exceeded", "")

	result, err := Grade(context.Background(), client, gradeImplementation, gradeTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Status != statusRunnerError {
		t.Errorf("expected status %q, got %q", statusRunnerError, result.Status)
	}
	if result.Passed {
		t.Error("expected Passed=false")
	}
	if len(result.Cases) != 0 {
		t.Errorf("expected no cases, got %v", result.Cases)
	}
}

func TestGrade_Judge0ErrorReturnsErrGradingUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	client := judge0.NewClient(server.URL, "test-key")

	_, err := Grade(context.Background(), client, gradeImplementation, gradeTests)
	if !errors.Is(err, ErrGradingUnavailable) {
		t.Fatalf("expected ErrGradingUnavailable, got %v", err)
	}
}

func TestGrade_MissingTestFromCrashedModuleCountsAsFailed(t *testing.T) {
	// test_sub is a real function in the canonical test source, but the
	// runner never printed PASS or FAIL for it — e.g. its module failed to
	// import because the candidate's code broke something test_sub's module
	// depends on. Grade must not silently treat "never ran" as "passed".
	tests := []problems.ProblemFile{{
		Path:    "test_main.py",
		Content: "def test_add():\n    assert add(1, 2) == 3\n\n\ndef test_sub():\n    assert sub(5, 2) == 3\n",
		Role:    problems.RoleTest,
	}}
	client := newFakeJudge0(t, 3, "Accepted", "PASS test_main.py::test_add\n")

	result, err := Grade(context.Background(), client, gradeImplementation, tests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected Passed=false when a known test never ran")
	}

	var found bool
	for _, c := range result.Cases {
		if c.TestID == "test_main.py::test_sub" {
			found = true
			if c.Passed {
				t.Error("expected the missing test to be recorded as failed, not passed")
			}
		}
	}
	if !found {
		t.Fatal("expected the missing test to appear in Cases as a failure, not be silently dropped")
	}
}

func TestGrade_AcceptedButNoOutcomesParsed_NotPassed(t *testing.T) {
	// Accepted but the runner printed no PASS/FAIL lines at all (e.g. no
	// test_*.py files were even discovered) — this must not be reported as
	// a pass.
	client := newFakeJudge0(t, 3, "Accepted", "")

	result, err := Grade(context.Background(), client, gradeImplementation, gradeTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Error("expected Passed=false when no test outcomes were parsed")
	}
}
