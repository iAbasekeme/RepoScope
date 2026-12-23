package tui

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

func testModel(t *testing.T, initial ...repoid.ID) model {
	t.Helper()
	c, err := github.New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	now := func() time.Time { return time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC) }
	return newModel(context.Background(), Config{
		Client:       c,
		InitialRepos: initial,
		NoColor:      true,
		Now:          now,
		Output:       &out,
	})
}

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func TestEmptyStartFocusesInput(t *testing.T) {
	m := testModel(t)
	if !m.input.Focused() {
		t.Fatal("expected input focused when no initial repos are given")
	}
	view := m.View()
	if !strings.Contains(view, "Enter a repository") {
		t.Errorf("unexpected empty view:\n%s", view)
	}
}

func TestInvalidInputShowsError(t *testing.T) {
	m := testModel(t)
	m.input.SetValue("not-a-repo")
	next, _ := m.Update(keyMsg("enter"))
	m = next.(model)
	if !strings.Contains(m.errMsg, "invalid repository") {
		t.Errorf("expected invalid repo error, got %q", m.errMsg)
	}
	if !strings.Contains(m.View(), "Error:") {
		t.Errorf("expected error banner in view:\n%s", m.View())
	}
}

func TestOverviewAndIssuesAndCompareFlow(t *testing.T) {
	id, _ := repoid.Parse("golang/go")
	m := testModel(t, id)
	if m.input.Focused() {
		t.Error("input should not be focused when an initial repo is given")
	}

	// Simulate repo loaded.
	repo := &github.Repo{
		FullName:      "golang/go",
		Description:   "The Go programming language",
		HTMLURL:       "https://github.com/golang/go",
		Stars:         138000,
		Forks:         19000,
		Watchers:      3300,
		OpenIssues:    10000,
		Language:      "Go",
		DefaultBranch: "master",
		License:       &github.License{SPDXID: "BSD-3-Clause"},
		CreatedAt:     time.Date(2014, 8, 19, 0, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, 12, 23, 17, 0, 0, 0, time.UTC),
		PushedAt:      time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC),
	}
	next, _ := m.Update(repoLoadedMsg{id: id, repo: repo})
	m = next.(model)

	// Simulate rate limit loaded.
	next, _ = m.Update(rateLimitLoadedMsg{limits: &github.RateLimits{
		Core: github.RateLimit{Resource: "core", Limit: 60, Remaining: 55, Reset: time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC)},
	}})
	m = next.(model)

	view := m.View()
	for _, want := range []string{"golang/go", "The Go programming language", "138,000", "BSD-3-Clause", "55/60"} {
		if !strings.Contains(view, want) {
			t.Errorf("overview missing %q:\n%s", want, view)
		}
	}

	// Add current repo to Compare with 'c'.
	next, _ = m.Update(keyMsg("c"))
	m = next.(model)
	if len(m.compareOrder) != 1 {
		t.Fatalf("compareOrder len = %d, want 1", len(m.compareOrder))
	}

	// Switch to Issues tab with '2' -> triggers loading.
	next, cmd := m.Update(keyMsg("2"))
	m = next.(model)
	if m.activeTab != tabIssues || !m.loadingIssues || cmd == nil {
		t.Fatalf("expected issues tab loading, tab=%v loading=%v cmd=%v", m.activeTab, m.loadingIssues, cmd != nil)
	}

	// Deliver issues.
	next, _ = m.Update(issuesLoadedMsg{
		id: id,
		report: render.IssuesReport{
			Repository: "golang/go",
			OpenIssues: 42,
			Exact:      true,
			Issues: []render.IssueSummary{
				{Number: 101, Title: "First issue", Author: "alice", Comments: 3, CreatedAt: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), URL: "https://github.com/golang/go/issues/101"},
				{Number: 100, Title: "Second issue", Author: "bob", Comments: 1, CreatedAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), URL: "https://github.com/golang/go/issues/100"},
			},
		},
	})
	m = next.(model)

	// Move cursor down with 'j'.
	next, _ = m.Update(keyMsg("j"))
	m = next.(model)
	if m.issueCursor != 1 {
		t.Errorf("issueCursor = %d, want 1", m.issueCursor)
	}
	issuesView := m.View()
	for _, want := range []string{"42 open issues", "First issue", "Second issue", "https://github.com/golang/go/issues/100"} {
		if !strings.Contains(issuesView, want) {
			t.Errorf("issues view missing %q:\n%s", want, issuesView)
		}
	}

	// Switch to Compare tab with '3', add a second repo, then remove one with 'd'.
	next, _ = m.Update(keyMsg("3"))
	m = next.(model)
	if m.activeTab != tabCompare {
		t.Fatalf("activeTab = %v, want tabCompare", m.activeTab)
	}

	id2, _ := repoid.Parse("spf13/cobra")
	m.compareOrder = append(m.compareOrder, "spf13/cobra")
	m.compareIDs["spf13/cobra"] = id2
	next, _ = m.Update(compareLoadedMsg{id: id2, repo: &github.Repo{
		FullName: "spf13/cobra", Stars: 40000, Forks: 3000, Language: "Go",
	}})
	m = next.(model)
	cmpView := m.View()
	for _, want := range []string{"golang/go", "spf13/cobra", "138,000", "40,000"} {
		if !strings.Contains(cmpView, want) {
			t.Errorf("compare view missing %q:\n%s", want, cmpView)
		}
	}

	// Remove selected column.
	next, _ = m.Update(keyMsg("d"))
	m = next.(model)
	if len(m.compareOrder) != 1 {
		t.Errorf("after remove, compareOrder len = %d, want 1", len(m.compareOrder))
	}
}

func TestCompareErrorDisplayed(t *testing.T) {
	id1, _ := repoid.Parse("good/one")
	id2, _ := repoid.Parse("missing/repo")
	m := testModel(t, id1, id2)
	if m.activeTab != tabCompare {
		t.Fatalf("expected Compare tab when >= 2 repos passed, got %v", m.activeTab)
	}
	next, _ := m.Update(compareLoadedMsg{id: id1, repo: &github.Repo{FullName: "good/one", Stars: 10}})
	m = next.(model)
	next, _ = m.Update(compareLoadedMsg{id: id2, err: errors.New("not found")})
	m = next.(model)

	view := m.View()
	if !strings.Contains(view, "Could not fetch:") || !strings.Contains(view, "missing/repo") {
		t.Errorf("expected failure in compare view:\n%s", view)
	}
}
