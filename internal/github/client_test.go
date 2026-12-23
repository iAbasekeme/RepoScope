package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.HandlerFunc, opts ...Option) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	all := append([]Option{WithBaseURL(srv.URL), WithRetryWait(time.Millisecond)}, opts...)
	c, err := New(all...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGetRepoSuccessAndHeaders(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/golang/go" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}
		if r.Header.Get("User-Agent") == "" || r.Header.Get("X-GitHub-Api-Version") == "" {
			t.Error("missing required headers")
		}
		w.Header().Set("X-RateLimit-Limit", "5000")
		w.Header().Set("X-RateLimit-Remaining", "4999")
		w.Header().Set("X-RateLimit-Resource", "core")
		w.Header().Set("X-RateLimit-Reset", "1700000000")
		fmt.Fprint(w, `{"full_name":"golang/go","stargazers_count":120000,"forks_count":17000,
			"subscribers_count":3400,"open_issues_count":9000,"license":{"spdx_id":"BSD-3-Clause"}}`)
	}, WithToken("secret"))

	r, err := c.GetRepo(context.Background(), "golang", "go")
	if err != nil {
		t.Fatal(err)
	}
	if r.FullName != "golang/go" || r.Stars != 120000 || r.Forks != 17000 || r.Watchers != 3400 {
		t.Errorf("unexpected repo: %+v", r)
	}
	rl := c.LastCoreRateLimit()
	if rl == nil || rl.Remaining != 4999 || rl.Limit != 5000 || rl.Reset.Unix() != 1700000000 {
		t.Errorf("unexpected rate limit: %+v", rl)
	}
}

func TestErrorClassification(t *testing.T) {
	reset := time.Now().Add(30 * time.Minute).Unix()
	tests := []struct {
		name    string
		status  int
		headers map[string]string
		body    string
		want    error
		check   func(t *testing.T, err error)
	}{
		{name: "not found", status: 404, body: `{"message":"Not Found"}`, want: ErrNotFound},
		{name: "unauthorized", status: 401, body: `{"message":"Bad credentials"}`, want: ErrUnauthorized},
		{name: "forbidden", status: 403, headers: map[string]string{"X-RateLimit-Remaining": "40", "X-RateLimit-Limit": "60"},
			body: `{"message":"Resource not accessible"}`, want: ErrForbidden},
		{name: "validation", status: 422, body: `{"message":"Validation Failed"}`, want: ErrValidation},
		{name: "server", status: 502, want: ErrServer},
		{
			name:   "primary rate limit",
			status: 403,
			headers: map[string]string{
				"X-RateLimit-Limit": "60", "X-RateLimit-Remaining": "0",
				"X-RateLimit-Reset": strconv.FormatInt(reset, 10), "X-RateLimit-Resource": "core",
			},
			body: `{"message":"API rate limit exceeded for 1.2.3.4."}`,
			want: ErrRateLimited,
			check: func(t *testing.T, err error) {
				var rl *RateLimitError
				if !errors.As(err, &rl) {
					t.Fatalf("not a RateLimitError: %T", err)
				}
				if rl.Secondary || rl.Limit != 60 || rl.Reset.Unix() != reset || rl.Resource != "core" || rl.Authenticated {
					t.Errorf("unexpected: %+v", rl)
				}
			},
		},
		{
			name:    "primary rate limit 429",
			status:  429,
			headers: map[string]string{"X-RateLimit-Limit": "60", "X-RateLimit-Remaining": "0"},
			want:    ErrRateLimited,
		},
		{
			name:    "secondary rate limit",
			status:  403,
			headers: map[string]string{"Retry-After": "42"},
			body:    `{"message":"You have exceeded a secondary rate limit."}`,
			want:    ErrRateLimited,
			check: func(t *testing.T, err error) {
				var rl *RateLimitError
				errors.As(err, &rl)
				if !rl.Secondary || rl.RetryAfter != 42*time.Second {
					t.Errorf("unexpected: %+v", rl)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tt.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			})
			_, err := c.GetRepo(context.Background(), "o", "r")
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v (%T), want %v", err, err, tt.want)
			}
			if tt.check != nil {
				tt.check(t, err)
			}
		})
	}
}

func TestServerErrorRetriedOnce(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, `{"full_name":"o/r"}`)
	})
	r, err := c.GetRepo(context.Background(), "o", "r")
	if err != nil {
		t.Fatal(err)
	}
	if r.FullName != "o/r" || calls.Load() != 2 {
		t.Errorf("repo=%+v calls=%d", r, calls.Load())
	}
}

func TestTimeout(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(time.Second):
		case <-r.Context().Done():
		}
	}, WithTimeout(20*time.Millisecond))
	_, err := c.GetRepo(context.Background(), "o", "r")
	var ne *NetworkError
	if !errors.As(err, &ne) || !ne.Timeout {
		t.Fatalf("expected timeout NetworkError, got %v (%T)", err, err)
	}
	if !errors.Is(err, ErrNetwork) {
		t.Error("expected errors.Is(err, ErrNetwork)")
	}
}

func TestListOpenIssuesFiltersPullRequests(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/issues" || r.URL.Query().Get("state") != "open" {
			t.Errorf("unexpected request %s", r.URL)
		}
		fmt.Fprint(w, `[
			{"number":5,"title":"PR","pull_request":{"url":"x"}},
			{"number":4,"title":"bug","user":{"login":"alice"},"labels":[{"name":"bug"}]},
			{"number":3,"title":"PR2","pull_request":{}},
			{"number":2,"title":"feature"},
			{"number":1,"title":"old"}
		]`)
	})
	issues, err := c.ListOpenIssues(context.Background(), "o", "r", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || issues[0].Number != 4 || issues[1].Number != 2 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if issues[0].User.Login != "alice" || issues[0].Labels[0].Name != "bug" {
		t.Errorf("fields not decoded: %+v", issues[0])
	}
}

func TestCountOpenIssues(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/issues" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if q := r.URL.Query().Get("q"); q != "repo:o/r type:issue state:open" {
			t.Errorf("q = %q", q)
		}
		fmt.Fprint(w, `{"total_count":321}`)
	})
	n, err := c.CountOpenIssues(context.Background(), "o", "r")
	if err != nil || n != 321 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestGetRateLimit(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"resources":{
			"core":{"limit":60,"remaining":12,"used":48,"reset":1700000000},
			"search":{"limit":10,"remaining":10,"used":0,"reset":1700000060}}}`)
	})
	rl, err := c.GetRateLimit(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rl.Core.Remaining != 12 || rl.Core.Used != 48 || rl.Search.Limit != 10 || rl.Search.Reset.Unix() != 1700000060 {
		t.Errorf("unexpected: %+v", rl)
	}
}
