package github

import (
	"encoding/json"
	"time"
)

// Repo is the subset of the GitHub repository object that RepoScope uses.
type Repo struct {
	FullName      string    `json:"full_name"`
	Description   string    `json:"description"`
	HTMLURL       string    `json:"html_url"`
	Homepage      string    `json:"homepage"`
	Language      string    `json:"language"`
	Stars         int       `json:"stargazers_count"`
	Forks         int       `json:"forks_count"`
	Watchers      int       `json:"subscribers_count"` // "watchers_count" is an alias of stars
	OpenIssues    int       `json:"open_issues_count"` // includes open pull requests
	SizeKB        int       `json:"size"`
	DefaultBranch string    `json:"default_branch"`
	Topics        []string  `json:"topics"`
	License       *License  `json:"license"`
	Archived      bool      `json:"archived"`
	Fork          bool      `json:"fork"`
	Visibility    string    `json:"visibility"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	PushedAt      time.Time `json:"pushed_at"`
}

// License describes a repository license.
type License struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	SPDXID string `json:"spdx_id"`
}

// User is a minimal GitHub user.
type User struct {
	Login string `json:"login"`
}

// Label is an issue label.
type Label struct {
	Name string `json:"name"`
}

// Issue is the subset of the GitHub issue object that RepoScope uses.
type Issue struct {
	Number      int              `json:"number"`
	Title       string           `json:"title"`
	HTMLURL     string           `json:"html_url"`
	User        User             `json:"user"`
	Labels      []Label          `json:"labels"`
	Comments    int              `json:"comments"`
	CreatedAt   time.Time        `json:"created_at"`
	PullRequest *json.RawMessage `json:"pull_request,omitempty"`
}

// IsPullRequest reports whether the issue is actually a pull request.
// The /issues endpoint returns both.
func (i Issue) IsPullRequest() bool { return i.PullRequest != nil }

// RateLimit is the quota state for one API resource (e.g. "core", "search").
type RateLimit struct {
	Resource  string    `json:"resource"`
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Used      int       `json:"used"`
	Reset     time.Time `json:"reset"`
}

// RateLimits is the result of GET /rate_limit.
type RateLimits struct {
	Core   RateLimit `json:"core"`
	Search RateLimit `json:"search"`
}
