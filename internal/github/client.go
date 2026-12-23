// Package github is a small, dependency-free client for the parts of the
// GitHub REST API that RepoScope needs, with explicit error and rate-limit
// classification.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the public GitHub REST API endpoint.
const DefaultBaseURL = "https://api.github.com/"

const (
	apiVersion   = "2022-11-28"
	defaultAgent = "reposcope"
	maxErrBody   = 64 << 10
)

// Client talks to the GitHub REST API.
type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	token      string
	userAgent  string
	retryWait  time.Duration

	mu       sync.Mutex
	lastCore *RateLimit
}

// Option configures a Client.
type Option func(*Client) error

// WithBaseURL overrides the API endpoint (used for tests or GitHub Enterprise).
func WithBaseURL(raw string) Option {
	return func(c *Client) error {
		if !strings.HasSuffix(raw, "/") {
			raw += "/"
		}
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("invalid base URL %q: %w", raw, err)
		}
		c.baseURL = u
		return nil
	}
}

// WithToken authenticates requests with a personal access token.
func WithToken(token string) Option {
	return func(c *Client) error { c.token = strings.TrimSpace(token); return nil }
}

// WithTimeout sets the per-request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) error { c.httpClient.Timeout = d; return nil }
}

// WithHTTPClient replaces the underlying HTTP client.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) error { c.httpClient = h; return nil }
}

// WithRetryWait sets the backoff before retrying a 5xx response.
func WithRetryWait(d time.Duration) Option {
	return func(c *Client) error { c.retryWait = d; return nil }
}

// New creates a Client.
func New(opts ...Option) (*Client, error) {
	base, _ := url.Parse(DefaultBaseURL)
	c := &Client{
		baseURL:    base,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		userAgent:  defaultAgent,
		retryWait:  time.Second,
	}
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Authenticated reports whether a token is configured.
func (c *Client) Authenticated() bool { return c.token != "" }

// LastCoreRateLimit returns the most recent core quota seen in response
// headers, or nil if no request has been made yet.
func (c *Client) LastCoreRateLimit() *RateLimit {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastCore == nil {
		return nil
	}
	rl := *c.lastCore
	return &rl
}

// get performs a GET request and decodes the JSON body into out.
// 5xx responses are retried once.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return c.wrapTransportErr(ctx.Err())
			case <-time.After(c.retryWait):
			}
		}
		err := c.doOnce(ctx, path, query, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !errors.Is(err, ErrServer) {
			return err
		}
	}
	return lastErr
}

func (c *Client) doOnce(ctx context.Context, path string, query url.Values, out any) error {
	u, err := c.baseURL.Parse(strings.TrimPrefix(path, "/"))
	if err != nil {
		return fmt.Errorf("building request URL: %w", err)
	}
	if query != nil {
		u.RawQuery = query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", c.userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return c.wrapTransportErr(err)
	}
	defer resp.Body.Close()

	if rl, ok := parseRateHeaders(resp.Header); ok && (rl.Resource == "" || rl.Resource == "core") {
		c.mu.Lock()
		c.lastCore = &rl
		c.mu.Unlock()
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.errorFromResponse(resp)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding GitHub response: %w", err)
	}
	return nil
}

func (c *Client) wrapTransportErr(err error) error {
	var ne net.Error
	timeout := errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
	return &NetworkError{Err: err, Timeout: timeout}
}

// errorFromResponse classifies a non-2xx response.
func (c *Client) errorFromResponse(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &payload)
	msg := payload.Message

	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusTooManyRequests:
		if rlErr := c.rateLimitError(resp, msg); rlErr != nil {
			return rlErr
		}
		if resp.StatusCode == http.StatusForbidden {
			return &APIError{StatusCode: resp.StatusCode, Message: msg, kind: ErrForbidden}
		}
		// 429 without recognizable headers: treat as secondary limit.
		return &RateLimitError{Secondary: true, RetryAfter: time.Minute, Authenticated: c.Authenticated(), Message: msg}
	case http.StatusNotFound:
		return &APIError{StatusCode: resp.StatusCode, Message: msg, kind: ErrNotFound}
	case http.StatusUnauthorized:
		return &APIError{StatusCode: resp.StatusCode, Message: msg, kind: ErrUnauthorized}
	case http.StatusUnprocessableEntity:
		return &APIError{StatusCode: resp.StatusCode, Message: msg, kind: ErrValidation}
	}
	if resp.StatusCode >= 500 {
		return &APIError{StatusCode: resp.StatusCode, Message: msg, kind: ErrServer}
	}
	return &APIError{StatusCode: resp.StatusCode, Message: msg}
}

// rateLimitError returns a *RateLimitError if the response indicates rate
// limiting, otherwise nil.
func (c *Client) rateLimitError(resp *http.Response, msg string) error {
	h := resp.Header

	// Secondary limits: Retry-After header, or an explicit message.
	if ra := h.Get("Retry-After"); ra != "" || strings.Contains(strings.ToLower(msg), "secondary rate limit") {
		wait := time.Minute
		if secs, err := strconv.Atoi(strings.TrimSpace(ra)); err == nil && secs >= 0 {
			wait = time.Duration(secs) * time.Second
		}
		return &RateLimitError{Secondary: true, RetryAfter: wait, Authenticated: c.Authenticated(), Message: msg}
	}

	// Primary limit: remaining quota is zero.
	if h.Get("X-RateLimit-Remaining") == "0" {
		rl, _ := parseRateHeaders(h)
		return &RateLimitError{
			Resource:      rl.Resource,
			Limit:         rl.Limit,
			Reset:         rl.Reset,
			Authenticated: c.Authenticated(),
			Message:       msg,
		}
	}
	if strings.Contains(strings.ToLower(msg), "rate limit") {
		rl, _ := parseRateHeaders(h)
		return &RateLimitError{Resource: rl.Resource, Limit: rl.Limit, Reset: rl.Reset, Authenticated: c.Authenticated(), Message: msg}
	}
	return nil
}

// parseRateHeaders extracts X-RateLimit-* headers.
func parseRateHeaders(h http.Header) (RateLimit, bool) {
	limit, err1 := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	remaining, err2 := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	if err1 != nil || err2 != nil {
		return RateLimit{}, false
	}
	rl := RateLimit{
		Resource:  h.Get("X-RateLimit-Resource"),
		Limit:     limit,
		Remaining: remaining,
	}
	if used, err := strconv.Atoi(h.Get("X-RateLimit-Used")); err == nil {
		rl.Used = used
	} else {
		rl.Used = limit - remaining
	}
	if reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		rl.Reset = time.Unix(reset, 0)
	}
	return rl, true
}
