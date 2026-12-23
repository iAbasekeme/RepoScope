package render

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/iAbasekeme/RepoScope/internal/github"
)

// ---------------------------------------------------------------- repo

// RepoView prints repository metadata as a key/value list.
func RepoView(w io.Writer, r *github.Repo, st Styler, now time.Time) error {
	var b strings.Builder

	title := st.Bold(r.FullName)
	var badges []string
	if r.Archived {
		badges = append(badges, st.Yellow("[archived]"))
	}
	if r.Fork {
		badges = append(badges, st.Dim("[fork]"))
	}
	if r.Visibility != "" && r.Visibility != "public" {
		badges = append(badges, st.Dim("["+r.Visibility+"]"))
	}
	if len(badges) > 0 {
		title += " " + strings.Join(badges, " ")
	}
	b.WriteString(title + "\n")
	if r.Description != "" {
		b.WriteString(r.Description + "\n")
	} else {
		b.WriteString(st.Dim("(no description)") + "\n")
	}
	b.WriteString(st.Cyan(r.HTMLURL) + "\n\n")
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}

	t := Table{Indent: "  ", Gap: 3}
	kv := func(k, v string) { t.AddRow(Cell{Text: k, Style: st.Dim}, Plain(v)) }

	kv("Stars", Count(r.Stars))
	kv("Forks", Count(r.Forks))
	kv("Watchers", Count(r.Watchers))
	kv("Open issues", Count(r.OpenIssues)+" (issues + pull requests)")
	kv("Language", orDash(r.Language))
	kv("License", licenseName(r.License))
	if len(r.Topics) > 0 {
		kv("Topics", strings.Join(r.Topics, ", "))
	}
	kv("Default branch", orDash(r.DefaultBranch))
	kv("Size", Size(r.SizeKB))
	kv("Created", fmt.Sprintf("%s (%s)", Date(r.CreatedAt), Ago(r.CreatedAt, now)))
	kv("Last updated", fmt.Sprintf("%s (%s)", Date(r.UpdatedAt), Ago(r.UpdatedAt, now)))
	kv("Last push", fmt.Sprintf("%s (%s)", Date(r.PushedAt), Ago(r.PushedAt, now)))
	if r.Homepage != "" {
		kv("Homepage", r.Homepage)
	}
	return t.Render(w)
}

// ---------------------------------------------------------------- issues

// IssuesReport is the view model for the issues command (also its JSON shape).
type IssuesReport struct {
	Repository string `json:"repository"`
	OpenIssues int    `json:"open_issues"`
	// Exact is false when the search API was unavailable and OpenIssues
	// falls back to the repository's combined issues + PRs count.
	Exact     bool           `json:"open_issues_exact"`
	CountNote string         `json:"count_note,omitempty"`
	Issues    []IssueSummary `json:"issues"`
}

// IssueSummary is a compact issue representation.
type IssueSummary struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	Labels    []string  `json:"labels"`
	Comments  int       `json:"comments"`
	CreatedAt time.Time `json:"created_at"`
	URL       string    `json:"url"`
}

// SummarizeIssue converts an API issue to an IssueSummary.
func SummarizeIssue(is github.Issue) IssueSummary {
	labels := make([]string, 0, len(is.Labels))
	for _, l := range is.Labels {
		labels = append(labels, l.Name)
	}
	return IssueSummary{
		Number:    is.Number,
		Title:     is.Title,
		Author:    is.User.Login,
		Labels:    labels,
		Comments:  is.Comments,
		CreatedAt: is.CreatedAt,
		URL:       is.HTMLURL,
	}
}

// IssuesView prints the issues report.
func IssuesView(w io.Writer, rep IssuesReport, st Styler, now time.Time) error {
	var header string
	if rep.Exact {
		header = fmt.Sprintf("%s: %s open issues %s", st.Bold(rep.Repository),
			st.Bold(Count(rep.OpenIssues)), st.Dim("(excluding pull requests)"))
	} else {
		header = fmt.Sprintf("%s: %s open issues + pull requests", st.Bold(rep.Repository),
			st.Bold(Count(rep.OpenIssues)))
	}
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}
	if rep.CountNote != "" {
		fmt.Fprintln(w, st.Dim("note: "+rep.CountNote))
	}
	fmt.Fprintln(w)

	if len(rep.Issues) == 0 {
		_, err := fmt.Fprintln(w, "No open issues.")
		return err
	}

	fmt.Fprintf(w, "Most recent %d open issues:\n\n", len(rep.Issues))
	t := Table{
		Indent:      "  ",
		Headers:     []string{"#", "TITLE", "AUTHOR", "LABELS", "COMMENTS", "OPENED"},
		HeaderStyle: st.Bold,
	}
	for _, is := range rep.Issues {
		t.AddRow(
			Cell{Text: fmt.Sprintf("#%d", is.Number), Style: st.Cyan},
			Plain(Truncate(is.Title, 60)),
			Plain(orDash(is.Author)),
			Cell{Text: Truncate(orDash(strings.Join(is.Labels, ", ")), 30), Style: st.Yellow},
			Plain(Count(is.Comments)),
			Cell{Text: Ago(is.CreatedAt, now), Style: st.Dim},
		)
	}
	return t.Render(w)
}

// ---------------------------------------------------------------- compare

// Failure records a repository that could not be fetched.
type Failure struct {
	Repository string `json:"repository"`
	Error      string `json:"error"`
}

// CompareReport is the JSON shape of the compare command.
type CompareReport struct {
	Repositories []*github.Repo `json:"repositories"`
	Errors       []Failure      `json:"errors,omitempty"`
}

// CompareView prints repositories side by side, highlighting the leader in
// each numeric row.
func CompareView(w io.Writer, rep CompareReport, st Styler, now time.Time) error {
	repos := rep.Repositories
	if len(repos) > 0 {
		headers := []string{""}
		for _, r := range repos {
			headers = append(headers, r.FullName)
		}
		t := Table{Headers: headers, HeaderStyle: st.Bold, Gap: 3}

		numeric := func(label string, get func(*github.Repo) int, highlight bool) {
			vals := make([]int, len(repos))
			for i, r := range repos {
				vals[i] = get(r)
			}
			best := leaders(vals, highlight)
			row := []Cell{{Text: label, Style: st.Dim}}
			for i, v := range vals {
				c := Plain(Count(v))
				if best[i] {
					c.Style = st.BoldGreen
				}
				row = append(row, c)
			}
			t.AddRow(row...)
		}
		text := func(label string, get func(*github.Repo) string) {
			row := []Cell{{Text: label, Style: st.Dim}}
			for _, r := range repos {
				row = append(row, Plain(get(r)))
			}
			t.AddRow(row...)
		}

		numeric("Stars", func(r *github.Repo) int { return r.Stars }, true)
		numeric("Forks", func(r *github.Repo) int { return r.Forks }, true)
		numeric("Watchers", func(r *github.Repo) int { return r.Watchers }, true)
		numeric("Open issues*", func(r *github.Repo) int { return r.OpenIssues }, false)
		text("Language", func(r *github.Repo) string { return orDash(r.Language) })
		text("License", func(r *github.Repo) string { return licenseName(r.License) })
		text("Created", func(r *github.Repo) string { return Date(r.CreatedAt) })

		// Most recent push is highlighted.
		pushes := make([]int, len(repos))
		for i, r := range repos {
			pushes[i] = int(r.PushedAt.Unix())
		}
		best := leaders(pushes, true)
		row := []Cell{{Text: "Last push", Style: st.Dim}}
		for i, r := range repos {
			c := Plain(Ago(r.PushedAt, now))
			if best[i] {
				c.Style = st.BoldGreen
			}
			row = append(row, c)
		}
		t.AddRow(row...)

		text("Archived", func(r *github.Repo) string {
			if r.Archived {
				return "yes"
			}
			return "no"
		})

		if err := t.Render(w); err != nil {
			return err
		}
		fmt.Fprintln(w)
		fmt.Fprintln(w, st.Dim("* open issues include pull requests"))
	}

	if len(rep.Errors) > 0 {
		if len(repos) > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, st.Red("Could not fetch:"))
		for _, f := range rep.Errors {
			fmt.Fprintf(w, "  %s: %s\n", st.Bold(f.Repository), f.Error)
		}
	}
	return nil
}

// leaders marks the indices holding the maximum value. Nothing is marked when
// highlighting is off, there is only one value, or all values are equal.
func leaders(vals []int, highlight bool) []bool {
	out := make([]bool, len(vals))
	if !highlight || len(vals) < 2 {
		return out
	}
	max, min := vals[0], vals[0]
	for _, v := range vals[1:] {
		if v > max {
			max = v
		}
		if v < min {
			min = v
		}
	}
	if max == min {
		return out
	}
	for i, v := range vals {
		out[i] = v == max
	}
	return out
}

// ---------------------------------------------------------------- rate limit

// RateLimitReport is the JSON shape of the rate-limit command.
type RateLimitReport struct {
	Authenticated bool               `json:"authenticated"`
	Resources     *github.RateLimits `json:"resources"`
}

// RateLimitView prints current API quotas.
func RateLimitView(w io.Writer, rep RateLimitReport, st Styler, now time.Time) error {
	auth := st.Green("yes")
	if !rep.Authenticated {
		auth = st.Yellow("no") + st.Dim(" (set GITHUB_TOKEN to raise the core limit to 5,000/hour)")
	}
	fmt.Fprintf(w, "Authenticated: %s\n\n", auth)

	t := Table{
		Indent:      "  ",
		Headers:     []string{"RESOURCE", "USED", "REMAINING", "LIMIT", "RESETS"},
		HeaderStyle: st.Bold,
	}
	for _, rl := range []github.RateLimit{rep.Resources.Core, rep.Resources.Search} {
		t.AddRow(
			Plain(rl.Resource),
			Plain(Count(rl.Used)),
			Cell{Text: Count(rl.Remaining), Style: remainingStyle(st, rl)},
			Plain(Count(rl.Limit)),
			Plain(fmt.Sprintf("%s (%s)", Clock(rl.Reset, now), Until(rl.Reset, now))),
		)
	}
	return t.Render(w)
}

func remainingStyle(st Styler, rl github.RateLimit) func(string) string {
	switch {
	case rl.Remaining == 0:
		return st.Red
	case rl.Limit > 0 && rl.Remaining*10 < rl.Limit:
		return st.Yellow
	}
	return st.Green
}

// ---------------------------------------------------------------- helpers

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func licenseName(l *github.License) string {
	if l == nil {
		return "-"
	}
	if l.SPDXID != "" && l.SPDXID != "NOASSERTION" {
		return l.SPDXID
	}
	return orDash(l.Name)
}
