package github

import (
	"errors"
	"fmt"
	"time"
)

// Sentinel errors. Use errors.Is to classify errors returned by the client.
var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrRateLimited  = errors.New("rate limited")
	ErrValidation   = errors.New("validation failed")
	ErrServer       = errors.New("server error")
	ErrNetwork      = errors.New("network error")
)

// APIError is a non-2xx response from GitHub.
type APIError struct {
	StatusCode int
	Message    string // GitHub's "message" field, if any
	kind       error
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("GitHub API error (HTTP %d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("GitHub API error (HTTP %d)", e.StatusCode)
}

// Unwrap exposes the sentinel classification (ErrNotFound, ErrServer, ...).
func (e *APIError) Unwrap() error { return e.kind }

// RateLimitError is returned when GitHub refuses a request due to rate limiting.
type RateLimitError struct {
	// Secondary is true for abuse/secondary limits (Retry-After based),
	// false for the primary hourly quota.
	Secondary     bool
	Resource      string        // "core", "search", ... (primary only)
	Limit         int           // requests per window (primary only)
	Reset         time.Time     // when the quota resets (primary only)
	RetryAfter    time.Duration // suggested wait (secondary only)
	Authenticated bool          // whether the request carried a token
	Message       string
}

func (e *RateLimitError) Error() string {
	if e.Secondary {
		return fmt.Sprintf("GitHub secondary rate limit exceeded; retry after %s", e.RetryAfter)
	}
	return fmt.Sprintf("GitHub API rate limit exceeded (%d requests); resets at %s",
		e.Limit, e.Reset.Format(time.RFC3339))
}

// Is lets errors.Is(err, ErrRateLimited) match.
func (e *RateLimitError) Is(target error) bool { return target == ErrRateLimited }

// NetworkError wraps transport-level failures (DNS, connection refused, timeouts).
type NetworkError struct {
	Err     error
	Timeout bool
}

func (e *NetworkError) Error() string {
	if e.Timeout {
		return "request to GitHub timed out"
	}
	return fmt.Sprintf("could not reach GitHub: %v", e.Err)
}

func (e *NetworkError) Unwrap() error { return e.Err }

// Is lets errors.Is(err, ErrNetwork) match.
func (e *NetworkError) Is(target error) bool { return target == ErrNetwork }
