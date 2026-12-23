package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

func (a *app) newIssuesCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "issues <owner/name>",
		Short: "Show open issue count and the most recent open issues",
		Long: `Show the number of open issues (excluding pull requests) and list the most
recently opened ones.

The exact count uses the GitHub search API, which has a stricter rate limit.
If it is unavailable, the repository's combined issues + pull requests count is
shown instead.`,
		Example: `  reposcope issues spf13/cobra
  reposcope issues golang/go --limit 20`,
		Args: argsRange(1, 1, "repository"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit < 0 || limit > 100 {
				return &usageError{err: fmt.Errorf("--limit must be between 0 and 100, got %d", limit)}
			}
			id, err := repoid.Parse(args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()

			// Fetch the repo first: it gives a clean 404 for missing repos
			// (search returns 422 instead) and a fallback issue count.
			repo, err := a.client.GetRepo(ctx, id.Owner, id.Name)
			if err != nil {
				return &repoError{repo: id.String(), err: err}
			}

			type countResult struct {
				n   int
				err error
			}
			countCh := make(chan countResult, 1)
			go func() {
				n, err := a.client.CountOpenIssues(ctx, id.Owner, id.Name)
				countCh <- countResult{n, err}
			}()

			issues, err := a.client.ListOpenIssues(ctx, id.Owner, id.Name, limit)
			if err != nil {
				return &repoError{repo: id.String(), err: err}
			}
			cr := <-countCh

			rep := render.IssuesReport{
				Repository: repo.FullName,
				Issues:     make([]render.IssueSummary, 0, len(issues)),
			}
			for _, is := range issues {
				rep.Issues = append(rep.Issues, render.SummarizeIssue(is))
			}
			if cr.err == nil {
				rep.OpenIssues, rep.Exact = cr.n, true
			} else {
				rep.OpenIssues = repo.OpenIssues
				if errors.Is(cr.err, github.ErrRateLimited) {
					rep.CountNote = "search API rate limit reached; exact issue count (excluding PRs) unavailable"
				} else {
					msg, _ := a.describe(cr.err)
					rep.CountNote = "exact issue count unavailable: " + msg
				}
			}

			if a.jsonOut {
				return render.JSON(a.stdout, rep)
			}
			return render.IssuesView(a.stdout, rep, a.styler, a.now())
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 10, "number of recent issues to list (0-100)")
	return cmd
}
