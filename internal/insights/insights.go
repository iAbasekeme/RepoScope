// Package insights contains data-gathering logic shared by the CLI commands
// and the interactive UI.
package insights

import (
	"context"
	"errors"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

// Issues builds an issues report for a repository that has already been
// fetched. The exact open-issue count comes from the search API; if that
// fails, the repository's combined issues + PRs count is used and
// CountNote explains why. describe turns a count error into a short message.
//
// An error is returned only if listing issues fails.
func Issues(ctx context.Context, c *github.Client, id repoid.ID, repo *github.Repo, limit int, describe func(error) string) (render.IssuesReport, error) {
	type countResult struct {
		n   int
		err error
	}
	countCh := make(chan countResult, 1)
	go func() {
		n, err := c.CountOpenIssues(ctx, id.Owner, id.Name)
		countCh <- countResult{n, err}
	}()

	issues, err := c.ListOpenIssues(ctx, id.Owner, id.Name, limit)
	cr := <-countCh
	if err != nil {
		return render.IssuesReport{}, err
	}

	rep := render.IssuesReport{
		Repository: repo.FullName,
		Issues:     make([]render.IssueSummary, 0, len(issues)),
	}
	for _, is := range issues {
		rep.Issues = append(rep.Issues, render.SummarizeIssue(is))
	}
	if cr.err == nil {
		rep.OpenIssues, rep.Exact = cr.n, true
		return rep, nil
	}

	rep.OpenIssues = repo.OpenIssues
	if errors.Is(cr.err, github.ErrRateLimited) {
		rep.CountNote = "search API rate limit reached; exact issue count (excluding PRs) unavailable"
	} else if describe != nil {
		rep.CountNote = "exact issue count unavailable: " + describe(cr.err)
	} else {
		rep.CountNote = "exact issue count unavailable: " + cr.err.Error()
	}
	return rep, nil
}
