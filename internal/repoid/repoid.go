// Package repoid parses and validates GitHub repository identifiers.
//
// Accepted forms:
//
//	owner/name
//	github.com/owner/name
//	https://github.com/owner/name(.git)(/extra/path)
package repoid

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrInvalid is matched (via errors.Is) by every validation error returned by Parse.
var ErrInvalid = errors.New("invalid repository")

var (
	// GitHub usernames/orgs: alphanumerics and single hyphens, 1-39 chars,
	// cannot start with a hyphen.
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	// Repository names: alphanumerics, '.', '_', '-', 1-100 chars.
	nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// ID identifies a repository on GitHub.
type ID struct {
	Owner string
	Name  string
}

// String returns the canonical "owner/name" form.
func (id ID) String() string { return id.Owner + "/" + id.Name }

// InvalidError describes why an input could not be parsed.
type InvalidError struct {
	Input  string
	Reason string
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("invalid repository %q: %s", e.Input, e.Reason)
}

// Is reports whether target is ErrInvalid.
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

// Parse normalizes and validates a repository reference.
func Parse(input string) (ID, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return ID{}, &InvalidError{Input: input, Reason: "expected owner/name"}
	}

	isURL := false
	lower := strings.ToLower(s)
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(lower, p) {
			s, lower, isURL = s[len(p):], lower[len(p):], true
			break
		}
	}
	if strings.HasPrefix(lower, "www.") {
		s, lower = s[4:], lower[4:]
	}
	if strings.HasPrefix(lower, "github.com/") {
		s, isURL = s[len("github.com/"):], true
	} else if isURL {
		return ID{}, &InvalidError{Input: input, Reason: "only github.com URLs are supported"}
	}

	// Drop query strings / fragments from pasted URLs.
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.Trim(s, "/")

	parts := strings.Split(s, "/")
	if isURL && len(parts) > 2 {
		parts = parts[:2] // e.g. github.com/owner/name/issues/12
	}
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ID{}, &InvalidError{Input: input, Reason: "expected owner/name"}
	}

	owner := parts[0]
	name := strings.TrimSuffix(parts[1], ".git")

	if !ownerRe.MatchString(owner) {
		return ID{}, &InvalidError{Input: input, Reason: fmt.Sprintf("%q is not a valid GitHub owner name", owner)}
	}
	if !nameRe.MatchString(name) || name == "." || name == ".." {
		return ID{}, &InvalidError{Input: input, Reason: fmt.Sprintf("%q is not a valid repository name", name)}
	}
	return ID{Owner: owner, Name: name}, nil
}
