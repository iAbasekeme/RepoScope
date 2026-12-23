package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const repoJSON = `{"full_name":%q,"description":"A test repo","html_url":"https://github.com/%[1]s",
	"stargazers_count":%d,"forks_count":%d,"subscribers_count":10,"open_issues_count":7,
	"language":"Go","license":{"spdx_id":"MIT"},"default_branch":"main",
	"created_at":"2020-01-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","pushed_at":"2026-12-20T00:00:00Z"}`

// fakeGitHub serves a handful of canned endpoints.
func fakeGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/good/one", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, repoJSON, "good/one", 1500, 20)
	})
	mux.HandleFunc("/repos/good/two", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, repoJSON, "good/two", 300, 90)
	})
	mux.HandleFunc("/repos/good/one/issues", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"number":9,"title":"a PR","pull_request":{}},
			{"number":8,"title":"Crash on startup","user":{"login":"alice"},"labels":[{"name":"bug"}],"comments":2,"created_at":"2026-12-22T00:00:00Z"}]`)
	})
	mux.HandleFunc("/search/issues", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"total_count":5}`)
	})
	mux.HandleFunc("/repos/limited/repo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Limit", "60")
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(20*time.Minute).Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
	})
	mux.HandleFunc("/repos/low/quota", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Limit", "60")
		w.Header().Set("X-RateLimit-Remaining", "3")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(20*time.Minute).Unix(), 10))
		fmt.Fprintf(w, repoJSON, "low/quota", 1, 1)
	})
	mux.HandleFunc("/rate_limit", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"resources":{"core":{"limit":60,"remaining":55,"used":5,"reset":1900000000},
			"search":{"limit":10,"remaining":10,"used":0,"reset":1900000000}}}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"Not Found"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func run(t *testing.T, srv *httptest.Server, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	var out, errb bytes.Buffer
	full := append([]string{"--api-url", srv.URL, "--no-color"}, args...)
	code = Run(context.Background(), full, &out, &errb)
	return out.String(), errb.String(), code
}

func TestRepoCommand(t *testing.T) {
	srv := fakeGitHub(t)
	out, errOut, code := run(t, srv, "repo", "https://github.com/good/one")
	if code != ExitOK {
		t.Fatalf("code=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{"good/one", "A test repo", "1,500", "MIT", "Go", "main"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRepoJSON(t *testing.T) {
	srv := fakeGitHub(t)
	out, _, code := run(t, srv, "repo", "good/one", "--json")
	if code != ExitOK {
		t.Fatalf("code=%d", code)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if v["stargazers_count"].(float64) != 1500 {
		t.Errorf("unexpected JSON: %v", v)
	}
}

func TestErrorsAndExitCodes(t *testing.T) {
	srv := fakeGitHub(t)
	tests := []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"invalid name", []string{"repo", "not-a-repo"}, ExitUsage, "invalid repository"},
		{"bad owner", []string{"repo", "bad_owner/x"}, ExitUsage, "not a valid GitHub owner"},
		{"missing arg", []string{"repo"}, ExitUsage, "expected 1 repository"},
		{"not found", []string{"repo", "missing/repo"}, ExitNotFound, `repository "missing/repo" not found`},
		{"rate limit", []string{"repo", "limited/repo"}, ExitRateLimited, "rate limit reached (60 requests/hour). Resets at"},
		{"rate limit tip", []string{"repo", "limited/repo"}, ExitRateLimited, "set GITHUB_TOKEN"},
		{"unknown command", []string{"bogus"}, ExitUsage, "unknown command"},
		{"bad flag", []string{"repo", "good/one", "--nope"}, ExitUsage, "unknown flag"},
		{"compare too few", []string{"compare", "good/one"}, ExitUsage, "at least 2"},
		{"compare duplicate", []string{"compare", "good/one", "GOOD/one"}, ExitUsage, "more than once"},
		{"ui invalid repo", []string{"ui", "not-a-repo"}, ExitUsage, "invalid repository"},
		{"ui with json", []string{"ui", "--json"}, ExitUsage, "--json cannot be used"},
		{"ui non-tty", []string{"ui", "good/one"}, ExitUsage, "requires an interactive terminal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, errOut, code := run(t, srv, tt.args...)
			if code != tt.code {
				t.Errorf("code = %d, want %d (stderr: %s)", code, tt.code, errOut)
			}
			if !strings.Contains(errOut, tt.msg) {
				t.Errorf("stderr missing %q: %s", tt.msg, errOut)
			}
		})
	}
}

func TestNetworkError(t *testing.T) {
	srv := fakeGitHub(t)
	srv.Close() // nothing listening any more
	_, errOut, code := run(t, srv, "repo", "good/one")
	if code != ExitNetwork || !strings.Contains(errOut, "could not reach GitHub") {
		t.Errorf("code=%d stderr=%s", code, errOut)
	}
}

func TestIssuesCommand(t *testing.T) {
	srv := fakeGitHub(t)
	out, errOut, code := run(t, srv, "issues", "good/one")
	if code != ExitOK {
		t.Fatalf("code=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{"5 open issues", "excluding pull requests", "#8", "Crash on startup", "alice", "bug"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "a PR") {
		t.Errorf("pull request should be filtered:\n%s", out)
	}
}

func TestCompareCommand(t *testing.T) {
	srv := fakeGitHub(t)
	out, errOut, code := run(t, srv, "compare", "good/one", "good/two")
	if code != ExitOK {
		t.Fatalf("code=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{"good/one", "good/two", "Stars", "1,500", "300", "Forks", "90"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestComparePartialFailure(t *testing.T) {
	srv := fakeGitHub(t)
	out, errOut, code := run(t, srv, "compare", "good/one", "missing/repo")
	if code != ExitError {
		t.Errorf("code=%d", code)
	}
	if !strings.Contains(out, "good/one") || !strings.Contains(out, `"missing/repo" not found`) {
		t.Errorf("stdout:\n%s", out)
	}
	if !strings.Contains(errOut, "could not fetch 1 of 2") {
		t.Errorf("stderr: %s", errOut)
	}
}

func TestCompareAllNotFound(t *testing.T) {
	srv := fakeGitHub(t)
	_, _, code := run(t, srv, "compare", "missing/a", "missing/b")
	if code != ExitNotFound {
		t.Errorf("code=%d, want %d", code, ExitNotFound)
	}
}

func TestCompareRateLimitAborts(t *testing.T) {
	srv := fakeGitHub(t)
	_, errOut, code := run(t, srv, "compare", "good/one", "limited/repo")
	if code != ExitRateLimited || !strings.Contains(errOut, "rate limit") {
		t.Errorf("code=%d stderr=%s", code, errOut)
	}
}

func TestLowQuotaWarning(t *testing.T) {
	srv := fakeGitHub(t)
	_, errOut, code := run(t, srv, "repo", "low/quota")
	if code != ExitOK {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(errOut, "warning: only 3 of 60") {
		t.Errorf("stderr: %s", errOut)
	}
}

func TestRateLimitCommand(t *testing.T) {
	srv := fakeGitHub(t)
	out, errOut, code := run(t, srv, "rate-limit")
	if code != ExitOK {
		t.Fatalf("code=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{"Authenticated: no", "core", "search", "55", "60"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}
