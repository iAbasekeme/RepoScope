package cli

import (
	"github.com/spf13/cobra"

	"github.com/iAbasekeme/RepoScope/internal/render"
)

func (a *app) newRateLimitCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "rate-limit",
		Aliases: []string{"quota"},
		Short:   "Show your current GitHub API quota",
		Long:    "Show remaining GitHub API requests and when the quota resets. This check does not consume quota.",
		Args:    argsRange(0, 0, "arguments"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			a.skipQuotaWarning = true
			rl, err := a.client.GetRateLimit(cmd.Context())
			if err != nil {
				return err
			}
			rep := render.RateLimitReport{Authenticated: a.client.Authenticated(), Resources: rl}
			if a.jsonOut {
				return render.JSON(a.stdout, rep)
			}
			return render.RateLimitView(a.stdout, rep, a.styler, a.now())
		},
	}
}
