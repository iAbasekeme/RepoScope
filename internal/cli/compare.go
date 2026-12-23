package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

const (
	maxCompare         = 10
	compareConcurrency = 4
)

func (a *app) newCompareCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "compare <owner/name> <owner/name> [owner/name...]",
		Short: "Compare repositories side by side",
		Long: fmt.Sprintf(`Compare 2 to %d repositories side by side. The leader in each popularity
metric is highlighted. Repositories that cannot be fetched are reported below
the table; the comparison stops early if the API rate limit is reached.`, maxCompare),
		Example: `  reposcope compare gin-gonic/gin labstack/echo gofiber/fiber
  reposcope compare facebook/react vuejs/core --json`,
		Args: argsRange(2, maxCompare, "repositories"),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Validate all names before making any requests.
			ids := make([]repoid.ID, 0, len(args))
			seen := map[string]bool{}
			for _, arg := range args {
				id, err := repoid.Parse(arg)
				if err != nil {
					return err
				}
				key := strings.ToLower(id.String())
				if seen[key] {
					return &usageError{err: fmt.Errorf("repository %s is listed more than once", id)}
				}
				seen[key] = true
				ids = append(ids, id)
			}

			type result struct {
				repo *github.Repo
				err  error
			}
			results := make([]result, len(ids))

			g, ctx := errgroup.WithContext(cmd.Context())
			g.SetLimit(compareConcurrency)
			for i, id := range ids {
				g.Go(func() error {
					r, err := a.client.GetRepo(ctx, id.Owner, id.Name)
					results[i] = result{repo: r, err: err}
					if errors.Is(err, github.ErrRateLimited) {
						return err // abort the remaining requests
					}
					return nil
				})
			}
			if err := g.Wait(); err != nil {
				return err
			}

			rep := render.CompareReport{Repositories: []*github.Repo{}}
			codes := map[int]bool{}
			for i, res := range results {
				if res.err != nil {
					msg, code := a.describe(&repoError{repo: ids[i].String(), err: res.err})
					rep.Errors = append(rep.Errors, render.Failure{Repository: ids[i].String(), Error: msg})
					codes[code] = true
					continue
				}
				rep.Repositories = append(rep.Repositories, res.repo)
			}

			if a.jsonOut {
				if err := render.JSON(a.stdout, rep); err != nil {
					return err
				}
			} else if err := render.CompareView(a.stdout, rep, a.styler, a.now()); err != nil {
				return err
			}

			if n := len(rep.Errors); n > 0 {
				code := ExitError
				if n == len(ids) && len(codes) == 1 {
					for c := range codes {
						code = c // every repo failed the same way
					}
				}
				return &partialError{
					msg:  fmt.Sprintf("could not fetch %d of %d repositories", n, len(ids)),
					code: code,
				}
			}
			return nil
		},
	}
}
