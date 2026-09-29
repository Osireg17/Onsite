// Package submissions holds the domain logic for a candidate's graded
// attempt at a problem: validating which files they may edit, grading their
// code against the problem's canonical (read-only) tests, and persisting the
// result.
package submissions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osiobomighie/onsite/server/internal/grading"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
)

// language is the only value submissions.language may hold in v1 (see the
// CHECK constraint in migrations/000002_create_submissions_table.up.sql).
const language = "python"

// Judge0 execution limits for candidate grading. Kept independent of
// internal/qa's own limits (even though the values happen to match today) —
// the two use cases are allowed to diverge without coordinating.
const (
	submissionCPUTimeSeconds = 10
	submissionMemoryKB       = 256000
	submissionGradeTimeout   = 60 * time.Second
)

// Bounds on one grading request's candidate files. MaxFileBytes matches the
// 1 MiB storage.maxObjectBytes read cap: a file the candidate can submit is a
// file we could read back. The aggregate bound is the HTTP body cap in
// cmd/api/handlers, not a separate sum here.
const (
	MaxFiles     = 10
	MaxFileBytes = 1 << 20
)

// judge0StatusAccepted is Judge0's status id for "the submission ran to
// completion with exit code 0".
const judge0StatusAccepted = 3

// GradeResult.Status values.
const (
	statusAccepted    = "accepted"
	statusRunnerError = "runner_error"
)

var (
	// ErrInvalidFile is returned when a submitted file's path is not one the
	// candidate is allowed to edit for this problem, or the submitted files
	// exceed the size/count bounds.
	ErrInvalidFile = errors.New("submissions: invalid file")
	// ErrGradingUnavailable is returned when the Judge0 call itself failed
	// (network/timeout) rather than the candidate's code failing tests.
	ErrGradingUnavailable = errors.New("submissions: grading service unavailable")
	// ErrGradingTimedOut identifies the retryable subset of unavailable
	// grading calls that exhausted Submit's synchronous deadline. It unwraps
	// to ErrGradingUnavailable so existing callers retain their 502 mapping.
	ErrGradingTimedOut = fmt.Errorf("%w: timed out", ErrGradingUnavailable)
)

// CandidateFile is one file from the request body. It has no Role — a
// submission's file role is always inferred server-side from the problem's
// canonical starter manifest (see BuildImplementation), never trusted from
// the client.
type CandidateFile struct {
	Path    string
	Content string
}

// TestCaseResult is one graded test's outcome.
type TestCaseResult struct {
	TestID  string `json:"test_id"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message,omitempty"`
}

// GradeResult is exactly what gets marshaled into submissions.test_results,
// and mirrors the response body. Status distinguishes "Judge0 finished
// normally, tests ran" (statusAccepted) from "the runner process itself
// didn't terminate normally" (statusRunnerError) — Cases is legitimately
// empty in the latter case.
type GradeResult struct {
	Status            string           `json:"status"`
	StatusDescription string           `json:"status_description"`
	Cases             []TestCaseResult `json:"cases"`
	Passed            bool             `json:"passed"`
}

// Submission is a persisted, graded attempt.
type Submission struct {
	ID        uuid.UUID
	ProblemID uuid.UUID
	Result    GradeResult
	CreatedAt time.Time
}

// HistoryItem is the compact representation of one attempt returned by the
// per-problem submission history endpoint. Grading internals and submitted
// file contents are intentionally excluded from this view.
type HistoryItem struct {
	ID        uuid.UUID `json:"id" format:"uuid"`
	Passed    bool      `json:"passed"`
	Language  string    `json:"language"`
	CreatedAt time.Time `json:"created_at"`
}

// ListHistory returns one page of a user's submissions for a problem, newest
// first, together with the total number of matching attempts. The count query
// starts from problems so an existing problem with no submissions can be
// distinguished from a missing problem.
//
// Preconditions:
//   - limit > 0 and <= 100
//   - offset >= 0
//
// Signals:
//   - No problem with problemID exists -> problems.ErrNotFound.
//   - DB error -> wrapped error.
func ListHistory(ctx context.Context, pool *pgxpool.Pool, userID string, problemID uuid.UUID, limit, offset int) ([]HistoryItem, int, error) {
	var total int
	err := pool.QueryRow(ctx, `
		SELECT COUNT(s.id)
		FROM problems p
		LEFT JOIN submissions s
		  ON s.problem_id = p.id AND s.user_id = $2
		WHERE p.id = $1
		GROUP BY p.id
	`, problemID, userID).Scan(&total)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, problems.ErrNotFound
		}
		return nil, 0, fmt.Errorf("submissions: listing history: counting: %w", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT id, passed, language, created_at
		FROM submissions
		WHERE user_id = $1 AND problem_id = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4
	`, userID, problemID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("submissions: listing history: querying: %w", err)
	}
	defer rows.Close()

	items := []HistoryItem{}
	for rows.Next() {
		var item HistoryItem
		if err := rows.Scan(&item.ID, &item.Passed, &item.Language, &item.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("submissions: listing history: scanning row: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("submissions: listing history: iterating rows: %w", err)
	}

	return items, total, nil
}

// ValidateCandidateFiles bounds a request's files before any database, bucket
// or Judge0 work is spent on them.
//
// Signals:
//   - more than MaxFiles files → ErrInvalidFile.
//   - any file's content larger than MaxFileBytes → ErrInvalidFile.
func ValidateCandidateFiles(files []CandidateFile) error {
	if len(files) > MaxFiles {
		return fmt.Errorf("%w: at most %d files may be submitted, got %d", ErrInvalidFile, MaxFiles, len(files))
	}
	for _, f := range files {
		if len(f.Content) > MaxFileBytes {
			return fmt.Errorf("%w: %q exceeds the %d byte file limit", ErrInvalidFile, f.Path, MaxFileBytes)
		}
	}
	return nil
}

// BuildImplementation validates submitted against canonical's starter-role
// entries and returns the full merged file set to grade: candidate content
// for every path they touched, canonical bucket content for every starter
// path they didn't.
//
// Signals:
//   - A submitted path that is not a starter-role path in canonical (this
//     includes every test/source/spec path, and any nonexistent path) →
//     ErrInvalidFile. This single check is what rejects a candidate trying
//     to overwrite a test file — test paths are never in the starter set,
//     so there is no separate "collides with a test path" branch needed.
//   - A submitted path failing problems.ValidPath → ErrInvalidFile.
//   - bucket.GetObject failure fetching an untouched starter file → wrapped
//     error.
func BuildImplementation(ctx context.Context, bucket *storage.Client, canonical []problems.ManifestEntry, submitted []CandidateFile) ([]problems.ProblemFile, error) {
	starterByPath := make(map[string]problems.ManifestEntry)
	for _, m := range canonical {
		if m.Role == problems.RoleStarter {
			starterByPath[m.Path] = m
		}
	}

	submittedByPath := make(map[string]string, len(submitted))
	for _, f := range submitted {
		if !problems.ValidPath(f.Path) {
			return nil, fmt.Errorf("%w: invalid path %q", ErrInvalidFile, f.Path)
		}
		if _, ok := starterByPath[f.Path]; !ok {
			return nil, fmt.Errorf("%w: %q is not an editable file for this problem", ErrInvalidFile, f.Path)
		}
		submittedByPath[f.Path] = f.Content
	}

	implementation := make([]problems.ProblemFile, 0, len(starterByPath))
	for path, entry := range starterByPath {
		if content, ok := submittedByPath[path]; ok {
			implementation = append(implementation, problems.ProblemFile{Path: path, Role: problems.RoleStarter, Content: content})
			continue
		}
		content, err := bucket.GetObject(ctx, entry.ObjectKey)
		if err != nil {
			return nil, fmt.Errorf("submissions: fetching starter file %q: %w", path, err)
		}
		implementation = append(implementation, problems.ProblemFile{Path: path, Role: problems.RoleStarter, Content: string(content)})
	}

	return implementation, nil
}

// FetchTestFiles fetches every test-role file's bytes fresh from the
// bucket, by canonical object key — never derived from or influenced by the
// request. Combined with BuildImplementation's path rejection, a
// candidate-controlled path can never end up in the zip under a test file's
// name.
//
// Signals:
//   - bucket.GetObject failure fetching any test file → wrapped error.
func FetchTestFiles(ctx context.Context, bucket *storage.Client, canonical []problems.ManifestEntry) ([]problems.ProblemFile, error) {
	var tests []problems.ProblemFile
	for _, m := range canonical {
		if m.Role != problems.RoleTest {
			continue
		}
		content, err := bucket.GetObject(ctx, m.ObjectKey)
		if err != nil {
			return nil, fmt.Errorf("submissions: fetching test file %q: %w", m.Path, err)
		}
		tests = append(tests, problems.ProblemFile{Path: m.Path, Role: problems.RoleTest, Content: string(content)})
	}
	return tests, nil
}

// Grade runs implementation+tests through Judge0 and maps the result to a
// GradeResult.
//
// Signals:
//   - The Judge0 call itself fails (network/timeout) → ErrGradingUnavailable
//     (wrapped). A non-Accepted terminal status is NOT an error here — it's
//     a legitimate graded outcome, persisted as statusRunnerError.
func Grade(ctx context.Context, client *judge0.Client, implementation, tests []problems.ProblemFile) (GradeResult, error) {
	result, outcomes, err := grading.Run(ctx, client, implementation, tests, judge0.Limits{
		CPUTimeSeconds: submissionCPUTimeSeconds,
		MemoryKB:       submissionMemoryKB,
	})
	if err != nil {
		return GradeResult{}, fmt.Errorf("%w: %w", ErrGradingUnavailable, err)
	}

	if result.StatusID != judge0StatusAccepted {
		return GradeResult{
			Status:            statusRunnerError,
			StatusDescription: result.StatusDescription,
			Passed:            false,
		}, nil
	}

	tracebacks := grading.ParseTracebacks(result.Stderr)

	caseByID := make(map[string]TestCaseResult, len(outcomes))
	for testID, passed := range outcomes {
		path, name, _ := strings.Cut(testID, "::")
		msg := tracebacks[testID]
		if msg == "" {
			msg = tracebacks[path] // module-level import error: runner emits "---TRACEBACK path" not "path::name"
		}
		caseByID[testID] = TestCaseResult{TestID: testID, Path: path, Name: name, Passed: passed, Message: msg}
	}

	// A test id statically discovered in the canonical test source but
	// absent from outcomes means its module crashed before that test could
	// run (e.g. a syntax error, or an import failure caused by the
	// candidate's own code change) — the runner script catches that and
	// moves on, so it still exits 0 and Judge0 still reports Accepted, even
	// though not every canonical test actually executed. Treating an
	// absent test as anything other than failed would let a submission
	// pass while a real test silently never ran.
	for _, expected := range expectedTestIDs(tests) {
		if _, ran := caseByID[expected.TestID]; !ran {
			caseByID[expected.TestID] = TestCaseResult{
				TestID:  expected.TestID,
				Path:    expected.Path,
				Name:    expected.Name,
				Passed:  false,
				Message: tracebacks[expected.Path],
			}
		}
	}

	cases := make([]TestCaseResult, 0, len(caseByID))
	allPassed := len(caseByID) > 0
	for _, c := range caseByID {
		cases = append(cases, c)
		if !c.Passed {
			allPassed = false
		}
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].TestID < cases[j].TestID })

	return GradeResult{
		Status:            statusAccepted,
		StatusDescription: result.StatusDescription,
		Cases:             cases,
		Passed:            allPassed,
	}, nil
}

// testFuncPattern matches a top-level Python test function definition,
// mirroring the runner script's own discovery rule (any name starting with
// "test_"). This is intentionally simple string scanning, not a Python
// parser — it only needs to find what the runner is expected to discover
// well enough to catch a test that silently never ran.
var testFuncPattern = regexp.MustCompile(`(?m)^def\s+(test_\w+)\s*\(`)

// expectedTestIDs statically discovers every test_* function defined in
// tests, independent of what Judge0's runner actually reported executing.
// This is what lets Grade tell "this test ran and failed" apart from "this
// test's module crashed before it could run at all" — the runner's own
// output cannot distinguish those on its own, since a crashed module simply
// prints nothing for the tests it contained.
func expectedTestIDs(tests []problems.ProblemFile) []TestCaseResult {
	var expected []TestCaseResult
	for _, f := range tests {
		for _, match := range testFuncPattern.FindAllStringSubmatch(f.Content, -1) {
			name := match[1]
			expected = append(expected, TestCaseResult{
				TestID: f.Path + "::" + name,
				Path:   f.Path,
				Name:   name,
				Passed: false,
			})
		}
	}
	return expected
}

// Save uploads the files the candidate actually submitted — not a full
// snapshot of every starter file — to this submission's own bucket key
// prefix, then inserts the submissions row. On failure, whatever was
// already uploaded is rolled back best-effort, mirroring
// problems.SaveAccepted's existing pattern.
//
// Signals:
//   - Bucket upload failure → wrapped error, uploaded files rolled back.
//   - Postgres insert failure → wrapped error, uploaded files rolled back.
func Save(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, userID string, problemID uuid.UUID, submitted []CandidateFile, result GradeResult) (uuid.UUID, time.Time, error) {
	submissionID := uuid.New()

	manifest := make([]problems.ManifestEntry, 0, len(submitted))
	uploadedKeys := make([]string, 0, len(submitted))

	for _, f := range submitted {
		key := objectKey(problemID, submissionID, f.Path)
		if err := bucket.Upload(ctx, key, []byte(f.Content)); err != nil {
			bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
			return uuid.Nil, time.Time{}, fmt.Errorf("submissions: uploading files: %w", err)
		}
		uploadedKeys = append(uploadedKeys, key)
		manifest = append(manifest, problems.ManifestEntry{Path: f.Path, Role: problems.RoleStarter, ObjectKey: key})
	}

	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
		return uuid.Nil, time.Time{}, fmt.Errorf("submissions: marshaling file manifest: %w", err)
	}
	resultJSON, err := json.Marshal(result)
	if err != nil {
		bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
		return uuid.Nil, time.Time{}, fmt.Errorf("submissions: marshaling test results: %w", err)
	}

	var createdAt time.Time
	err = pool.QueryRow(ctx,
		`INSERT INTO submissions (id, user_id, problem_id, language, file_manifest, test_results, passed)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING created_at`,
		submissionID, userID, problemID, language, manifestJSON, resultJSON, result.Passed,
	).Scan(&createdAt)
	if err != nil {
		bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
		return uuid.Nil, time.Time{}, fmt.Errorf("submissions: saving submission: %w", err)
	}

	return submissionID, createdAt, nil
}

// objectKey builds the bucket key a submission's file is stored under.
// Namespaced under "submissions" — not a problems.FileRole value — so it
// can never collide with a problem's own "{problemID}/{role}/{path}" tree.
func objectKey(problemID, submissionID uuid.UUID, path string) string {
	return fmt.Sprintf("%s/submissions/%s/%s", problemID, submissionID, path)
}

// gradeFiles resolves the problem's python variant, validates and merges the
// candidate files over the canonical starter files, fetches the canonical
// tests, and grades — everything Submit and Run share, minus persistence.
//
// Callers are expected to have put a grading deadline on ctx; every error
// return passes through gradingDeadlineError so a deadline that fires while
// reading canonical assets stays retryable rather than looking like a bug.
//
// Signals:
//   - No problem, or no python variant → problems.ErrNotFound.
//   - A submitted path is not editable for this problem, or the files exceed
//     the ValidateCandidateFiles bounds → ErrInvalidFile.
//   - The Judge0 call itself failed → ErrGradingUnavailable.
//   - ctx's grading deadline expired → ErrGradingTimedOut.
//   - Any other failure (bucket read) → wrapped error.
func gradeFiles(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, judge0Client *judge0.Client, problemID uuid.UUID, files []CandidateFile) (GradeResult, error) {
	if err := ValidateCandidateFiles(files); err != nil {
		return GradeResult{}, err
	}

	variant, err := problems.GetProblemVariant(ctx, pool, problemID, language)
	if err != nil {
		return GradeResult{}, gradingDeadlineError(err)
	}

	implementation, err := BuildImplementation(ctx, bucket, variant.Manifest, files)
	if err != nil {
		return GradeResult{}, gradingDeadlineError(err)
	}

	tests, err := FetchTestFiles(ctx, bucket, variant.Manifest)
	if err != nil {
		return GradeResult{}, gradingDeadlineError(err)
	}

	result, err := Grade(ctx, judge0Client, implementation, tests)
	if err != nil {
		return GradeResult{}, gradingDeadlineError(err)
	}

	return result, nil
}

// Run grades a candidate's files without persisting anything — the ephemeral
// "Run Tests" path. It never writes a submissions row or uploads to the
// bucket, so it takes no userID and produces no History entry.
//
// Signals: identical to gradeFiles (no problem/variant → problems.ErrNotFound,
// bad path → ErrInvalidFile, Judge0 failure → ErrGradingUnavailable, grading
// deadline expired → ErrGradingTimedOut).
func Run(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, judge0Client *judge0.Client, problemID uuid.UUID, files []CandidateFile) (*GradeResult, error) {
	ctx, cancel := submissionGradeContext(ctx, submissionGradeTimeout)
	defer cancel()

	result, err := gradeFiles(ctx, pool, bucket, judge0Client, problemID, files)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Submit is the full orchestration a caller uses: grade the candidate's files
// (see gradeFiles) and persist the attempt. This is the "Submit" path — the
// only thing that writes a submissions row and, when passed, marks the problem
// completed. This is the function cmd/api wires into the create-submission
// handler.
//
// Signals:
//   - No problem, or no python variant → problems.ErrNotFound.
//   - A submitted path is not editable for this problem → ErrInvalidFile.
//   - The Judge0 call itself failed → ErrGradingUnavailable. Nothing is
//     persisted in this case.
//   - The grading deadline expired → ErrGradingTimedOut.
//   - Any other failure (bucket read, DB write) → wrapped error.
func Submit(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, judge0Client *judge0.Client, userID string, problemID uuid.UUID, files []CandidateFile) (*Submission, error) {
	ctx, cancel := submissionGradeContext(ctx, submissionGradeTimeout)
	defer cancel()

	// gradeFiles already maps a deadline to ErrGradingTimedOut; only Save is
	// outside its reach, so it is the one call left to wrap here.
	result, err := gradeFiles(ctx, pool, bucket, judge0Client, problemID, files)
	if err != nil {
		return nil, err
	}

	id, createdAt, err := Save(ctx, pool, bucket, userID, problemID, files, result)
	if err != nil {
		return nil, gradingDeadlineError(err)
	}

	return &Submission{ID: id, ProblemID: problemID, Result: result, CreatedAt: createdAt}, nil
}

// submissionGradeContext gives the complete synchronous grading path one
// deadline, including canonical asset reads and persistence. A caller can
// cancel earlier; its deadline is never extended.
func submissionGradeContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, timeout)
}

// gradingDeadlineError keeps timeouts at the public domain boundary
// retryable, including a deadline that fires while reading assets or saving
// a result rather than inside Judge0 itself. The timeout sentinel lets the
// HTTP boundary distinguish this candidate-facing case from other Judge0
// availability failures while preserving ErrGradingUnavailable compatibility.
func gradingDeadlineError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrGradingTimedOut, err)
	}
	return err
}
