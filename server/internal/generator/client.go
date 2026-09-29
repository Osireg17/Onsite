package generator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	defaultClientTimeout = 10 * time.Second
	maxResponseBytes     = 1 << 20
)

var ErrUpstream = errors.New("generator: upstream error")

type Client struct {
	baseURL string
	http    *http.Client
}

type StartResult struct {
	RunID         uuid.UUID
	Status        RunStatus
	AlreadyActive bool
}

func NewClient(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultClientTimeout}
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: httpClient}
}

// StartRun asks the generator to queue one generation run.
//
// It never retries: a timeout after the generator committed the run would
// otherwise double-trigger.
//
// Signals:
//   - 202 → StartResult with AlreadyActive false
//   - 409 → StartResult with AlreadyActive true, nil error
//   - anything else (transport failure, timeout, other status, undecodable
//     body) → error wrapping ErrUpstream
func (c *Client) StartRun(ctx context.Context) (StartResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/generate", nil)
	if err != nil {
		return StartResult{}, fmt.Errorf("%w: building request: %v", ErrUpstream, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return StartResult{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return StartResult{}, fmt.Errorf("%w: reading response: %v", ErrUpstream, err)
	}

	switch resp.StatusCode {
	case http.StatusAccepted:
		var out enqueueResponse
		if err := json.Unmarshal(body, &out); err != nil || out.ID == uuid.Nil {
			return StartResult{}, fmt.Errorf("%w: undecodable 202 body", ErrUpstream)
		}
		return StartResult{RunID: out.ID, Status: out.Status}, nil
	case http.StatusConflict:
		// A plain {"error": ...} body (finalizing job) decodes to a zero ID,
		// which is still a valid "already active" answer.
		var out enqueueResponse
		if err := json.Unmarshal(body, &out); err != nil {
			return StartResult{}, fmt.Errorf("%w: undecodable 409 body", ErrUpstream)
		}
		return StartResult{RunID: out.ID, Status: out.Status, AlreadyActive: true}, nil
	default:
		return StartResult{}, fmt.Errorf("%w: unexpected status %d", ErrUpstream, resp.StatusCode)
	}
}
