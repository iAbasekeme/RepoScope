// Package cli wires RepoScope's commands together.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
)

// Version is set at build time via -ldflags "-X .../internal/cli.Version=v1.2.3".
var Version = "dev"

// app holds global options and shared state for all commands.
type app struct {
	// flags
	token   string
	jsonOut bool
	timeout time.Duration
	noColor bool
	apiURL  string

	// wiring
	stdout, stderr io.Writer
	now            func() time.Time
	client         *github.Client
	styler         render.Styler
	errStyler      render.Styler

	skipQuotaWarning bool
}

// Run executes the CLI with the given arguments and returns the process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	a := &app{stdout: stdout, stderr: stderr, now: time.Now}
	a.errStyler = render.NewStyler(stderr, false)

	root := a.newRootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.ExecuteContext(ctx); err != nil {
		if a.noColor {
			a.errStyler = render.Styler{}
		}
		msg, code := a.describe(err)
		fmt.Fprintln(stderr, a.errStyler.Red("error:")+" "+msg)
		return code
	}
	return ExitOK
}

func (a *app) newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "reposcope",
		Short: "Inspect GitHub repositories from your terminal",
		Long: `RepoScope retrieves public repository information from the GitHub REST API:
popularity (stars, forks, watchers), metadata, issue activity, and side-by-side
comparisons.

Unauthenticated requests are limited to 60 per hour. Set GITHUB_TOKEN (or pass
--token) to raise the limit to 5,000 per hour.`,
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return a.setup()
		},
		PersistentPostRunE: func(cmd *cobra.Command, _ []string) error {
			a.warnLowQuota()
			return nil
		},
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &usageError{err: err}
	})

	pf := root.PersistentFlags()
	pf.StringVar(&a.token, "token", "", "GitHub token (default: $GITHUB_TOKEN or $GH_TOKEN)")
	pf.BoolVar(&a.jsonOut, "json", false, "output JSON instead of tables")
	pf.DurationVar(&a.timeout, "timeout", 10*time.Second, "per-request timeout")
	pf.BoolVar(&a.noColor, "no-color", false, "disable colored output (also honors $NO_COLOR)")
	pf.StringVar(&a.apiURL, "api-url", "", "GitHub API base URL (default: $REPOSCOPE_API_URL or https://api.github.com)")
	_ = pf.MarkHidden("api-url")

	root.AddCommand(
		a.newRepoCmd(),
		a.newIssuesCmd(),
		a.newCompareCmd(),
		a.newRateLimitCmd(),
		a.newUICmd(),
	)
	return root
}

// setup builds the API client from flags and environment.
func (a *app) setup() error {
	if a.timeout <= 0 {
		return &usageError{err: fmt.Errorf("--timeout must be positive, got %s", a.timeout)}
	}
	token := a.token
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}
	if token == "" {
		token = os.Getenv("GH_TOKEN")
	}
	apiURL := a.apiURL
	if apiURL == "" {
		apiURL = os.Getenv("REPOSCOPE_API_URL")
	}

	opts := []github.Option{github.WithToken(token), github.WithTimeout(a.timeout)}
	if apiURL != "" {
		opts = append(opts, github.WithBaseURL(apiURL))
	}
	c, err := github.New(opts...)
	if err != nil {
		return &usageError{err: err}
	}
	a.client = c
	a.styler = render.NewStyler(a.stdout, a.noColor)
	if a.noColor {
		a.errStyler = render.Styler{}
	}
	return nil
}

// warnLowQuota prints a warning to stderr when under 10% of the core quota remains.
func (a *app) warnLowQuota() {
	if a.skipQuotaWarning || a.client == nil {
		return
	}
	rl := a.client.LastCoreRateLimit()
	if rl == nil || rl.Limit == 0 || rl.Remaining*10 >= rl.Limit {
		return
	}
	now := a.now()
	var b strings.Builder
	fmt.Fprintf(&b, "%s only %d of %d GitHub API requests remaining; resets at %s (%s).",
		a.errStyler.Yellow("warning:"), rl.Remaining, rl.Limit,
		render.Clock(rl.Reset, now), render.Until(rl.Reset, now))
	if !a.client.Authenticated() {
		b.WriteString(" Set GITHUB_TOKEN to raise the limit to 5,000/hour.")
	}
	fmt.Fprintln(a.stderr, b.String())
}

// argsRange validates the number of positional arguments, returning usage errors.
func argsRange(min, max int, what string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		switch {
		case min == max && len(args) != min:
			return &usageError{err: fmt.Errorf("expected %d %s, got %d (see '%s --help')", min, what, len(args), cmd.CommandPath())}
		case len(args) < min:
			return &usageError{err: fmt.Errorf("expected at least %d %s, got %d (see '%s --help')", min, what, len(args), cmd.CommandPath())}
		case max > 0 && len(args) > max:
			return &usageError{err: fmt.Errorf("expected at most %d %s, got %d", max, what, len(args))}
		}
		return nil
	}
}
