package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
	"github.com/iAbasekeme/RepoScope/internal/tui"
)

func (a *app) newUICmd() *cobra.Command {
	return &cobra.Command{
		Use:     "ui [owner/name...]",
		Aliases: []string{"tui"},
		Short:   "Launch the interactive terminal UI",
		Long: `Launch a full-screen terminal UI to search repositories, switch between
Overview, Issues, and Compare tabs, and monitor your GitHub API rate limit.

Pass one repository to open it directly on Overview, or two or more to open
them side by side in Compare.`,
		Example: `  reposcope ui
  reposcope ui golang/go
  reposcope ui gin-gonic/gin labstack/echo`,
		Args: argsRange(0, maxCompare, "repositories"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.jsonOut {
				return &usageError{err: fmt.Errorf("--json cannot be used with the interactive ui command")}
			}
			ids := make([]repoid.ID, 0, len(args))
			for _, arg := range args {
				id, err := repoid.Parse(arg)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			if !render.IsTerminal(a.stdout) {
				return &usageError{err: fmt.Errorf("reposcope ui requires an interactive terminal")}
			}

			a.skipQuotaWarning = true
			return tui.Run(cmd.Context(), tui.Config{
				Client:       a.client,
				InitialRepos: ids,
				Describe: func(err error) string {
					msg, _ := a.describe(err)
					return msg
				},
				NoColor: a.noColor,
				Now:     a.now,
				Input:   os.Stdin,
				Output:  a.stdout,
			})
		},
	}
}
