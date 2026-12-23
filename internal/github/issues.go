package github

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// maxIssuePages bounds pagination when many open items are pull requests.
const maxIssuePages = 5

// ListOpenIssues returns up to limit of the most recently created open issues,
// excluding pull requests.
func (c *Client) ListOpenIssues(ctx context.Context, owner, name string, limit int) ([]Issue, error) {
	if limit <= 0 {
		return nil, nil
	}
	perPage := limit * 2 // leave headroom for PRs that will be filtered out
	if perPage < 30 {
		perPage = 30
	}
	if perPage > 100 {
		perPage = 100
	}

	path := "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/issues"
	issues := make([]Issue, 0, limit)
	for page := 1; page <= maxIssuePages; page++ {
		q := url.Values{
			"state":     {"open"},
			"sort":      {"created"},
			"direction": {"desc"},
			"per_page":  {strconv.Itoa(perPage)},
			"page":      {strconv.Itoa(page)},
		}
		var batch []Issue
		if err := c.get(ctx, path, q, &batch); err != nil {
			return nil, err
		}
		for _, is := range batch {
			if is.IsPullRequest() {
				continue
			}
			issues = append(issues, is)
			if len(issues) == limit {
				return issues, nil
			}
		}
		if len(batch) < perPage {
			break
		}
	}
	return issues, nil
}

// CountOpenIssues returns the exact number of open issues (excluding pull
// requests) using the search API. Note the search API has a stricter rate
// limit than the core API.
func (c *Client) CountOpenIssues(ctx context.Context, owner, name string) (int, error) {
	q := url.Values{
		"q":        {fmt.Sprintf("repo:%s/%s type:issue state:open", owner, name)},
		"per_page": {"1"},
	}
	var res struct {
		TotalCount int `json:"total_count"`
	}
	if err := c.get(ctx, "search/issues", q, &res); err != nil {
		return 0, err
	}
	return res.TotalCount, nil
}
