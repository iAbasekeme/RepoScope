package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

// Exit codes.
const (
	ExitOK          = 0
	ExitError       = 1 // generic / partial failure
	ExitUsage       = 2 // bad arguments or invalid repository name
	ExitNotFound    = 3 // repository does not exist (or is private)
	ExitAuth        = 4 // bad token / forbidden
	ExitRateLimited = 5 // primary or secondary rate limit
	ExitNetwork     = 6 // network failure, timeout, or GitHub 5xx
	ExitInterrupted = 130
)

// usageError marks invalid command-line usage.
type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

// repoError attaches the repository a failure relates to.
type repoError struct {
	repo string
	err  error
}

func (e *repoError) Error() string { return e.repo + ": " + e.err.Error() }
func (e *repoError) Unwrap() error { return e.err }

// partialError reports that some (or all) repositories in a batch failed.
type partialError struct {
	msg  string
	code int
}

func (e *partialError) Error() string { return e.msg }

// describe converts an error into a user-facing message and exit code.
func (a *app) describe(err error) (string, int) {
	var (
		usage   *usageError
		partial *partialError
		rlErr   *github.RateLimitError
		netErr  *github.NetworkError
		apiErr  *github.APIError
		rErr    *repoError
	)
	repo := ""
	if errors.As(err, &rErr) {
		repo = rErr.repo
	}

	switch {
	case errors.As(err, &partial):
		return partial.msg, partial.code

	case errors.As(err, &usage):
		return usage.Error(), ExitUsage

	case errors.Is(err, repoid.ErrInvalid):
		var inv *repoid.InvalidError
		if errors.As(err, &inv) {
			return inv.Error() + " (expected owner/name, e.g. golang/go)", ExitUsage
		}
		return err.Error(), ExitUsage

	case strings.HasPrefix(err.Error(), "unknown command"),
		strings.HasPrefix(err.Error(), "unknown flag"):
		return err.Error(), ExitUsage

	case errors.Is(err, context.Canceled):
		return "interrupted", ExitInterrupted

	case errors.As(err, &rlErr):
		return a.rateLimitMessage(rlErr), ExitRateLimited

	case errors.Is(err, github.ErrNotFound):
		if repo != "" {
			return fmt.Sprintf("repository %q not found (it may be private, renamed, or misspelled)", repo), ExitNotFound
		}
		return "the requested resource was not found on GitHub", ExitNotFound

	case errors.Is(err, github.ErrUnauthorized):
		return "authentication failed (HTTP 401): check your GitHub token (--token, GITHUB_TOKEN or GH_TOKEN)", ExitAuth

	case errors.Is(err, github.ErrForbidden):
		msg := "access denied by GitHub (HTTP 403)"
		if errors.As(err, &apiErr) && apiErr.Message != "" {
			msg += ": " + apiErr.Message
		}
		return withRepo(repo, msg), ExitAuth

	case errors.As(err, &netErr):
		if netErr.Timeout {
			return fmt.Sprintf("request to GitHub timed out after %s (try --timeout)", a.timeout), ExitNetwork
		}
		return fmt.Sprintf("could not reach GitHub: %v", netErr.Err), ExitNetwork

	case errors.Is(err, github.ErrServer):
		code := 0
		if errors.As(err, &apiErr) {
			code = apiErr.StatusCode
		}
		return withRepo(repo, fmt.Sprintf("GitHub returned a server error (HTTP %d); try again later", code)), ExitNetwork
	}
	return err.Error(), ExitError
}

func withRepo(repo, msg string) string {
	if repo == "" {
		return msg
	}
	return repo + ": " + msg
}

func (a *app) rateLimitMessage(e *github.RateLimitError) string {
	if e.Secondary {
		return fmt.Sprintf("GitHub secondary rate limit hit (too many requests in a short time). Retry after %s.", e.RetryAfter)
	}

	now := a.now()
	var b strings.Builder
	window := "hour"
	if e.Resource == "search" {
		b.WriteString("GitHub search API rate limit reached")
		window = "minute"
	} else {
		b.WriteString("GitHub API rate limit reached")
	}
	if e.Limit > 0 {
		fmt.Fprintf(&b, " (%s requests/%s)", render.Count(e.Limit), window)
	}
	if !e.Reset.IsZero() {
		fmt.Fprintf(&b, ". Resets at %s (%s).", render.Clock(e.Reset, now), render.Until(e.Reset, now))
	} else {
		b.WriteString(".")
	}
	if !e.Authenticated {
		b.WriteString("\nTip: set GITHUB_TOKEN (or pass --token) to raise the limit to 5,000 requests/hour.")
	}
	return b.String()
}
