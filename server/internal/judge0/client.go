// Package judge0 is a minimal client for Judge0 Shared Cloud, scoped to this
// project's one use case: submit a program (a language id, source code, and
// optional additional files) and get back its execution result. It is not a
// general-purpose Judge0 SDK — both api (candidate grading) and generator
// (QA harness) are expected to use it for exactly that one operation.
package judge0

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"go.uber.org/zap"
)

// statusProcessing is the highest non-terminal Judge0 status ID (1 = In
// Queue, 2 = Processing). Any status ID greater than this means Judge0 has
// finished handling the submission, successfully or not.
const statusProcessing = 2

const (
	defaultPollInterval = 500 * time.Millisecond
	maxPollInterval     = 5 * time.Second
)

// defaultHTTPTimeout bounds each individual HTTP request (submission create,
// each poll) so a stalled connection can't block Run forever when the
// caller's context has no deadline. It is unrelated to how long a submission
// itself takes to finish executing, since Run polls with a fresh request.
const defaultHTTPTimeout = 30 * time.Second

// Client is a Judge0 Shared Cloud REST API client, accessed via RapidAPI's
// gateway (judge0-ce.p.rapidapi.com) rather than Judge0's own auth scheme.
type Client struct {
	baseURL      string
	apiKey       string
	rapidAPIHost string
	httpClient   *http.Client
	pollInterval time.Duration
}

// NewClient builds a Client against a Judge0 Shared Cloud instance served
// through RapidAPI. baseURL and apiKey are both required; apiKey is sent as
// the x-rapidapi-key header, and x-rapidapi-host is derived from baseURL's
// hostname, on every request.
func NewClient(baseURL, apiKey string) *Client {
	host := baseURL
	if parsed, err := url.Parse(baseURL); err == nil && parsed.Host != "" {
		host = parsed.Host
	}

	return &Client{
		baseURL:      baseURL,
		apiKey:       apiKey,
		rapidAPIHost: host,
		httpClient:   &http.Client{Timeout: defaultHTTPTimeout},
		pollInterval: defaultPollInterval,
	}
}

// Limits bounds a single submission's execution. Judge0's own defaults must
// never be relied on, so both fields are required on every call.
type Limits struct {
	CPUTimeSeconds float64
	MemoryKB       int
}

// Result is the subset of a finished Judge0 submission this project needs.
type Result struct {
	StatusID          int
	StatusDescription string
	Stdout            string
	Stderr            string
	CompileOutput     string
}

// RunRequest is a submission's program: which language to run it as, its
// entry-point source, and any extra files that should sit alongside it in
// the sandbox (e.g. other modules it imports).
type RunRequest struct {
	LanguageID         int
	SourceCode         string
	AdditionalFilesZip []byte
}

// Run submits req and blocks until Judge0 reaches a terminal status for it
// or ctx is done.
//
// Constraints:
//   - limits are always sent explicitly; Judge0's own defaults are never used.
//
// Signals:
//   - Network failure, or a non-2xx response (including auth failure),
//     creating or polling the submission → wrapped error.
//   - Judge0's create response has no submission token → error.
//   - ctx is done before the submission reaches a terminal status → ctx.Err().
func (c *Client) Run(ctx context.Context, req RunRequest, limits Limits) (Result, error) {
	token, err := c.createSubmission(ctx, req, limits)
	if err != nil {
		zap.L().Warn("judge0: failed to create submission",
			zap.Float64("cpu_time_limit", limits.CPUTimeSeconds),
			zap.Int("memory_limit_kb", limits.MemoryKB),
			zap.Error(err),
		)
		return Result{}, fmt.Errorf("judge0: create submission: %w", err)
	}
	zap.L().Info("judge0: submission created", zap.String("token", token))

	for attempt := 1; ; attempt++ {
		result, err := c.getSubmission(ctx, token)
		if err != nil {
			zap.L().Warn("judge0: polling for submission result failed",
				zap.String("token", token),
				zap.Int("attempt", attempt),
				zap.Error(err),
			)
			return Result{}, fmt.Errorf("judge0: get submission: %w", err)
		}
		if result.StatusID > statusProcessing {
			zap.L().Info("judge0: submission finished",
				zap.String("token", token),
				zap.Int("status_id", result.StatusID),
				zap.String("status_description", result.StatusDescription),
				zap.Int("attempts", attempt),
			)
			return result, nil
		}

		select {
		case <-ctx.Done():
			zap.L().Warn("judge0: gave up waiting for submission to reach a terminal status",
				zap.String("token", token),
				zap.Int("attempts", attempt),
				zap.Error(ctx.Err()),
			)
			return Result{}, ctx.Err()
		case <-time.After(c.pollDelay(attempt)):
		}
	}
}

func (c *Client) pollDelay(attempt int) time.Duration {
	delay := c.pollInterval
	for attempt > 1 && delay < maxPollInterval {
		delay *= 2
		attempt--
	}
	if delay > maxPollInterval {
		return maxPollInterval
	}
	return delay
}

type createSubmissionRequest struct {
	LanguageID      int     `json:"language_id"`
	SourceCode      string  `json:"source_code"`
	AdditionalFiles string  `json:"additional_files,omitempty"`
	CPUTimeLimit    float64 `json:"cpu_time_limit"`
	MemoryLimit     int     `json:"memory_limit"`
}

type createSubmissionResponse struct {
	Token string `json:"token"`
}

func (c *Client) createSubmission(ctx context.Context, req RunRequest, limits Limits) (string, error) {
	zap.L().Info("judge0: create submission request", zap.Int("language_id", req.LanguageID), zap.Any("limits", limits))

	var additionalFiles string
	if req.AdditionalFilesZip != nil {
		additionalFiles = base64.StdEncoding.EncodeToString(req.AdditionalFilesZip)
	}

	payload, err := json.Marshal(createSubmissionRequest{
		LanguageID:      req.LanguageID,
		SourceCode:      base64.StdEncoding.EncodeToString([]byte(req.SourceCode)),
		AdditionalFiles: additionalFiles,
		CPUTimeLimit:    limits.CPUTimeSeconds,
		MemoryLimit:     limits.MemoryKB,
	})

	if err != nil {
		return "", err
	}

	respBody, err := c.do(ctx, http.MethodPost, "/submissions?base64_encoded=true&wait=false", payload)
	if err != nil {
		return "", err
	}

	var decoded createSubmissionResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return "", err
	}
	if decoded.Token == "" {
		return "", fmt.Errorf("response missing submission token")
	}

	return decoded.Token, nil
}

type submissionResponse struct {
	Status struct {
		ID          int    `json:"id"`
		Description string `json:"description"`
	} `json:"status"`
	Stdout        *string `json:"stdout"`
	Stderr        *string `json:"stderr"`
	CompileOutput *string `json:"compile_output"`
}

func (c *Client) getSubmission(ctx context.Context, token string) (Result, error) {
	path := fmt.Sprintf("/submissions/%s?base64_encoded=true&fields=status,stdout,stderr,compile_output", url.PathEscape(token))
	respBody, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return Result{}, err
	}

	var decoded submissionResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return Result{}, err
	}

	stdout, err := decodeBase64Field(decoded.Stdout)
	if err != nil {
		return Result{}, fmt.Errorf("decoding stdout: %w", err)
	}
	stderr, err := decodeBase64Field(decoded.Stderr)
	if err != nil {
		return Result{}, fmt.Errorf("decoding stderr: %w", err)
	}
	compileOutput, err := decodeBase64Field(decoded.CompileOutput)
	if err != nil {
		return Result{}, fmt.Errorf("decoding compile_output: %w", err)
	}

	return Result{
		StatusID:          decoded.Status.ID,
		StatusDescription: decoded.Status.Description,
		Stdout:            stdout,
		Stderr:            stderr,
		CompileOutput:     compileOutput,
	}, nil
}

// do issues an authenticated request against the Judge0 API and returns the
// response body, or an error including the status code and body for any
// non-2xx response.
func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-rapidapi-key", c.apiKey)
	req.Header.Set("x-rapidapi-host", c.rapidAPIHost)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

func decodeBase64Field(field *string) (string, error) {
	if field == nil {
		return "", nil
	}
	decoded, err := base64.StdEncoding.DecodeString(*field)
	if err != nil {
		return "", err
	}
	return string(decoded), nil
}
