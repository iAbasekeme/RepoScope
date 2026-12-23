package cli

import (
	"github.com/spf13/cobra"

	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

func (a *app) newRepoCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "repo <owner/name>",
		Aliases: []string{"info"},
		Short:   "Show repository description, popularity, and metadata",
		Example: `  reposcope repo golang/go
  reposcope repo https://github.com/spf13/cobra
  reposcope repo kubernetes/kubernetes --json`,
		Args: argsRange(1, 1, "repository"),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := repoid.Parse(args[0])
			if err != nil {
				return err
			}
			r, err := a.client.GetRepo(cmd.Context(), id.Owner, id.Name)
			if err != nil {
				return &repoError{repo: id.String(), err: err}
			}
			if a.jsonOut {
				return render.JSON(a.stdout, r)
			}
			return render.RepoView(a.stdout, r, a.styler, a.now())
		},
	}
}
