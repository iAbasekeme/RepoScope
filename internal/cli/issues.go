package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/iAbasekeme/RepoScope/internal/insights"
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

			rep, err := insights.Issues(ctx, a.client, id, repo, limit, func(err error) string {
				msg, _ := a.describe(err)
				return msg
			})
			if err != nil {
				return &repoError{repo: id.String(), err: err}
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
