package tui

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
)

func (m model) View() string {
	var sections []string

	// Title bar + search input
	header := m.st.header.Render("RepoScope")
	if m.isBusy() {
		header += "  " + m.spin.View() + m.st.dim.Render(" fetching...")
	}
	sections = append(sections, header)
	sections = append(sections, m.renderInputBar())
	sections = append(sections, m.renderTabs())

	if m.errMsg != "" {
		sections = append(sections, m.st.errBox.Render("Error: "+m.errMsg))
	} else if m.statusMsg != "" {
		sections = append(sections, m.st.dim.Render(m.statusMsg))
	}

	var body string
	switch m.activeTab {
	case tabOverview:
		body = m.renderOverview()
	case tabIssues:
		body = m.renderIssues()
	case tabCompare:
		body = m.renderCompare()
	}
	sections = append(sections, body)

	top := strings.Join(sections, "\n")
	footer := m.renderStatusBar()

	// Push the status bar toward the bottom of the screen when there is room.
	topLines := strings.Count(top, "\n") + 1
	footerLines := strings.Count(footer, "\n") + 1
	if pad := m.height - topLines - footerLines - 1; pad > 0 {
		return top + strings.Repeat("\n", pad+1) + footer
	}
	return top + "\n\n" + footer
}

func (m model) renderInputBar() string {
	label := "Repo: "
	if m.activeTab == tabCompare {
		label = "Add to compare: "
	}
	content := m.st.dim.Render(label) + m.input.View()
	if m.input.Focused() {
		return m.st.inputFocus.Render(content)
	}
	return m.st.inputBox.Render(content)
}

func (m model) renderTabs() string {
	compareLabel := "3 Compare"
	if n := len(m.compareOrder); n > 0 {
		compareLabel = fmt.Sprintf("3 Compare (%d)", n)
	}
	labels := []string{"1 Overview", "2 Issues", compareLabel}
	rendered := make([]string, len(labels))
	for i, lbl := range labels {
		if tab(i) == m.activeTab {
			rendered[i] = m.st.tabActive.Render(lbl)
		} else {
			rendered[i] = m.st.tabInactive.Render(lbl)
		}
	}
	return m.st.tabBar.Render(lipgloss.JoinHorizontal(lipgloss.Top, rendered...))
}

func (m model) renderOverview() string {
	if m.loadingRepo {
		return m.spin.View() + " Loading repository..."
	}
	if m.repo == nil {
		return m.st.dim.Render("Enter a repository (e.g. golang/go or https://github.com/spf13/cobra) and press Enter.")
	}

	r := m.repo
	now := m.now()
	var b strings.Builder

	title := m.st.title.Render(r.FullName)
	var badges []string
	if r.Archived {
		badges = append(badges, m.st.badge.Render("[archived]"))
	}
	if r.Fork {
		badges = append(badges, m.st.dim.Render("[fork]"))
	}
	if r.Visibility != "" && r.Visibility != "public" {
		badges = append(badges, m.st.dim.Render("["+r.Visibility+"]"))
	}
	if len(badges) > 0 {
		title += " " + strings.Join(badges, " ")
	}
	b.WriteString(title + "\n")
	if r.Description != "" {
		b.WriteString(r.Description + "\n")
	} else {
		b.WriteString(m.st.dim.Render("(no description)") + "\n")
	}
	b.WriteString(m.st.url.Render(r.HTMLURL) + "\n\n")

	// Stat cards
	card := func(label, value string) string {
		return m.st.card.Render(m.st.cardLabel.Render(label) + "\n" + m.st.cardValue.Render(value))
	}
	cards := lipgloss.JoinHorizontal(lipgloss.Top,
		card("Stars", render.Count(r.Stars)),
		card("Forks", render.Count(r.Forks)),
		card("Watchers", render.Count(r.Watchers)),
		card("Open issues*", render.Count(r.OpenIssues)),
	)
	b.WriteString(cards + "\n\n")

	// Metadata table
	dimFn := styleFn(m.st.dim)
	t := render.Table{Indent: "  ", Gap: 3}
	kv := func(k, v string) {
		t.AddRow(render.Cell{Text: k, Style: dimFn}, render.Plain(v))
	}
	kv("Language", orDash(r.Language))
	kv("License", licenseName(r.License))
	if len(r.Topics) > 0 {
		kv("Topics", strings.Join(r.Topics, ", "))
	}
	kv("Default branch", orDash(r.DefaultBranch))
	kv("Size", render.Size(r.SizeKB))
	kv("Created", fmt.Sprintf("%s (%s)", render.Date(r.CreatedAt), render.Ago(r.CreatedAt, now)))
	kv("Last updated", fmt.Sprintf("%s (%s)", render.Date(r.UpdatedAt), render.Ago(r.UpdatedAt, now)))
	kv("Last push", fmt.Sprintf("%s (%s)", render.Date(r.PushedAt), render.Ago(r.PushedAt, now)))
	if r.Homepage != "" {
		kv("Homepage", r.Homepage)
	}
	var buf bytes.Buffer
	_ = t.Render(&buf)
	b.WriteString(buf.String())
	b.WriteString("\n" + m.st.dim.Render("  * open issues on Overview include pull requests; switch to tab 2 for exact issue count"))
	return b.String()
}

func (m model) renderIssues() string {
	if m.loadingRepo || m.loadingIssues {
		return m.spin.View() + " Loading open issues..."
	}
	if m.currentID == nil || m.repo == nil {
		return m.st.dim.Render("Load a repository first to inspect its open issues.")
	}
	if m.issues == nil {
		return m.st.dim.Render("Press r to load open issues.")
	}

	rep := *m.issues
	now := m.now()
	var b strings.Builder

	if rep.Exact {
		fmt.Fprintf(&b, "%s: %s open issues %s\n",
			m.st.bold.Render(rep.Repository),
			m.st.bold.Render(render.Count(rep.OpenIssues)),
			m.st.dim.Render("(excluding pull requests)"))
	} else {
		fmt.Fprintf(&b, "%s: %s open issues + pull requests\n",
			m.st.bold.Render(rep.Repository),
			m.st.bold.Render(render.Count(rep.OpenIssues)))
	}
	if rep.CountNote != "" {
		b.WriteString(m.st.yellow.Render("note: "+rep.CountNote) + "\n")
	}
	b.WriteString("\n")

	if len(rep.Issues) == 0 {
		b.WriteString(m.st.dim.Render("No open issues."))
		return b.String()
	}

	vis := m.visibleIssueRows()
	start := m.issueScroll
	end := start + vis
	if end > len(rep.Issues) {
		end = len(rep.Issues)
	}

	titleWidth := m.width - 54
	if titleWidth < 24 {
		titleWidth = 24
	}
	if titleWidth > 64 {
		titleWidth = 64
	}

	for i := start; i < end; i++ {
		is := rep.Issues[i]
		prefix := "  "
		if i == m.issueCursor {
			prefix = "> "
		}
		num := fmt.Sprintf("#%-6d", is.Number)
		title := render.Truncate(is.Title, titleWidth)
		author := render.Truncate(orDash(is.Author), 14)
		age := render.Ago(is.CreatedAt, now)
		line := fmt.Sprintf("%s%s  %-*s  %-14s  %s", prefix, num, titleWidth, title, author, age)
		if i == m.issueCursor {
			b.WriteString(m.st.selectedRow.Render(line) + "\n")
		} else {
			b.WriteString(fmt.Sprintf("%s%s  %-*s  %s  %s\n",
				prefix,
				m.st.cyan.Render(num),
				titleWidth, title,
				m.st.dim.Render(fmt.Sprintf("%-14s", author)),
				m.st.dim.Render(age),
			))
		}
	}

	// Selected issue details footer
	if m.issueCursor >= 0 && m.issueCursor < len(rep.Issues) {
		sel := rep.Issues[m.issueCursor]
		b.WriteString("\n")
		b.WriteString(m.st.bold.Render(fmt.Sprintf("#%d %s", sel.Number, sel.Title)) + "\n")
		meta := fmt.Sprintf("by %s · %d comments · opened %s", orDash(sel.Author), sel.Comments, render.Ago(sel.CreatedAt, now))
		if len(sel.Labels) > 0 {
			meta += " · labels: " + strings.Join(sel.Labels, ", ")
		}
		b.WriteString(m.st.dim.Render(meta) + "\n")
		if sel.URL != "" {
			b.WriteString(m.st.url.Render(sel.URL))
		}
	}
	return b.String()
}

func (m model) renderCompare() string {
	if len(m.compareOrder) == 0 {
		return m.st.dim.Render("No repositories in Compare yet. Press / to add repos (e.g. gin-gonic/gin labstack/echo), or press c on Overview to add the current repo.")
	}

	now := m.now()
	var repos []*github.Repo
	var repoKeys []string
	var failures []render.Failure
	for _, key := range m.compareOrder {
		if r, ok := m.compareRepos[key]; ok {
			repos = append(repos, r)
			repoKeys = append(repoKeys, key)
		} else if msg, ok := m.compareErrors[key]; ok {
			failures = append(failures, render.Failure{Repository: m.compareIDs[key].String(), Error: msg})
		}
	}

	var b strings.Builder

	// Column selector strip so the user knows which repo 'd' will remove.
	var chips []string
	for i, key := range m.compareOrder {
		label := m.compareIDs[key].String()
		if m.compareLoading[key] {
			label += " …"
		}
		if i == m.compareCursor {
			chips = append(chips, m.st.selectedRow.Render(" "+label+" "))
		} else {
			chips = append(chips, m.st.dim.Render(" "+label+" "))
		}
	}
	b.WriteString(strings.Join(chips, " ") + "\n\n")

	if len(repos) > 0 {
		headers := []string{""}
		for _, r := range repos {
			headers = append(headers, r.FullName)
		}
		dimFn := styleFn(m.st.dim)
		boldGreenFn := styleFn(m.st.boldGreen)
		t := render.Table{Headers: headers, HeaderStyle: styleFn(m.st.bold), Gap: 3}

		numeric := func(label string, get func(*github.Repo) int, highlight bool) {
			vals := make([]int, len(repos))
			for i, r := range repos {
				vals[i] = get(r)
			}
			best := leaders(vals, highlight)
			row := []render.Cell{{Text: label, Style: dimFn}}
			for i, v := range vals {
				c := render.Plain(render.Count(v))
				if best[i] {
					c.Style = boldGreenFn
				}
				row = append(row, c)
			}
			t.AddRow(row...)
		}
		text := func(label string, get func(*github.Repo) string) {
			row := []render.Cell{{Text: label, Style: dimFn}}
			for _, r := range repos {
				row = append(row, render.Plain(get(r)))
			}
			t.AddRow(row...)
		}

		numeric("Stars", func(r *github.Repo) int { return r.Stars }, true)
		numeric("Forks", func(r *github.Repo) int { return r.Forks }, true)
		numeric("Watchers", func(r *github.Repo) int { return r.Watchers }, true)
		numeric("Open issues*", func(r *github.Repo) int { return r.OpenIssues }, false)
		text("Language", func(r *github.Repo) string { return orDash(r.Language) })
		text("License", func(r *github.Repo) string { return licenseName(r.License) })
		text("Created", func(r *github.Repo) string { return render.Date(r.CreatedAt) })

		pushes := make([]int, len(repos))
		for i, r := range repos {
			pushes[i] = int(r.PushedAt.Unix())
		}
		best := leaders(pushes, true)
		row := []render.Cell{{Text: "Last push", Style: dimFn}}
		for i, r := range repos {
			c := render.Plain(render.Ago(r.PushedAt, now))
			if best[i] {
				c.Style = boldGreenFn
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

		var buf bytes.Buffer
		_ = t.Render(&buf)
		b.WriteString(buf.String())
		b.WriteString("\n" + m.st.dim.Render("* open issues include pull requests"))
		_ = repoKeys
	} else if len(m.compareLoading) > 0 {
		b.WriteString(m.spin.View() + " Loading repositories...")
	}

	if len(failures) > 0 {
		b.WriteString("\n\n" + m.st.red.Render("Could not fetch:") + "\n")
		for _, f := range failures {
			fmt.Fprintf(&b, "  %s: %s\n", m.st.bold.Render(f.Repository), f.Error)
		}
	}
	return b.String()
}

func (m model) renderStatusBar() string {
	var help string
	if m.input.Focused() {
		help = "enter submit · esc cancel · ctrl+c quit"
	} else {
		switch m.activeTab {
		case tabIssues:
			help = "/ search · j/k scroll · 1-3/tab switch · c compare · r refresh · q quit"
		case tabCompare:
			help = "/ add repo · h/l select · d remove · x clear · 1-3/tab switch · r refresh · q quit"
		default:
			help = "/ search · 1-3/tab switch · c add to compare · r refresh · q quit"
		}
	}

	quota := "API: ..."
	if m.rateLimits != nil {
		core := m.rateLimits.Core
		remStr := fmt.Sprintf("%s/%s", render.Count(core.Remaining), render.Count(core.Limit))
		switch {
		case core.Remaining == 0:
			remStr = m.st.red.Render(remStr)
		case core.Limit > 0 && core.Remaining*10 < core.Limit:
			remStr = m.st.yellow.Render(remStr)
		default:
			remStr = m.st.green.Render(remStr)
		}
		auth := "unauth"
		if m.client.Authenticated() {
			auth = "token"
		}
		reset := ""
		if !core.Reset.IsZero() {
			reset = fmt.Sprintf(" (resets %s)", render.Until(core.Reset, m.now()))
		}
		quota = fmt.Sprintf("API [%s]: %s%s", auth, remStr, reset)
	}

	line := m.st.help.Render(help) + "   " + quota
	return m.st.statusBar.Width(m.width).Render(line)
}

func styleFn(s lipgloss.Style) func(string) string {
	return func(str string) string { return s.Render(str) }
}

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
