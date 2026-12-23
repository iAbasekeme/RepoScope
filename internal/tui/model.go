// Package tui implements RepoScope's interactive terminal UI using Bubble Tea.
package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/iAbasekeme/RepoScope/internal/github"
	"github.com/iAbasekeme/RepoScope/internal/insights"
	"github.com/iAbasekeme/RepoScope/internal/render"
	"github.com/iAbasekeme/RepoScope/internal/repoid"
)

const (
	defaultIssueLimit = 20
	maxCompareRepos   = 10
)

type tab int

const (
	tabOverview tab = iota
	tabIssues
	tabCompare
)

// Config configures an interactive RepoScope session.
type Config struct {
	Client       *github.Client
	InitialRepos []repoid.ID
	Describe     func(error) string
	NoColor      bool
	Now          func() time.Time
	Input        io.Reader
	Output       io.Writer
}

// Run starts the full-screen terminal UI and blocks until the user quits or
// ctx is canceled.
func Run(ctx context.Context, cfg Config) error {
	if cfg.Output == nil {
		cfg.Output = os.Stdout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Describe == nil {
		cfg.Describe = func(err error) string { return err.Error() }
	}

	m := newModel(ctx, cfg)
	opts := []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithOutput(cfg.Output),
		tea.WithAltScreen(),
	}
	if cfg.Input != nil {
		opts = append(opts, tea.WithInput(cfg.Input))
	}
	p := tea.NewProgram(m, opts...)
	_, err := p.Run()
	return err
}

// --- async messages ---

type repoLoadedMsg struct {
	id   repoid.ID
	repo *github.Repo
	err  error
}

type issuesLoadedMsg struct {
	id     repoid.ID
	report render.IssuesReport
	err    error
}

type compareLoadedMsg struct {
	id   repoid.ID
	repo *github.Repo
	err  error
}

type rateLimitLoadedMsg struct {
	limits *github.RateLimits
	err    error
}

// --- model ---

type model struct {
	ctx      context.Context
	client   *github.Client
	describe func(error) string
	now      func() time.Time
	st       styles

	width  int
	height int

	activeTab tab
	input     textinput.Model
	spin      spinner.Model

	// Overview / Issues state
	currentID     *repoid.ID
	repo          *github.Repo
	loadingRepo   bool
	issues        *render.IssuesReport
	loadingIssues bool
	issueCursor   int
	issueScroll   int

	// Compare state
	compareOrder   []string // lowercased owner/name keys in insertion order
	compareIDs     map[string]repoid.ID
	compareRepos   map[string]*github.Repo
	compareErrors  map[string]string
	compareLoading map[string]bool
	compareCursor  int

	// Rate limit & feedback
	rateLimits *github.RateLimits
	errMsg     string
	statusMsg  string
}

func newModel(ctx context.Context, cfg Config) model {
	if cfg.Output == nil {
		cfg.Output = os.Stdout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Describe == nil {
		cfg.Describe = func(err error) string { return err.Error() }
	}

	ti := textinput.New()
	ti.Placeholder = "owner/name or https://github.com/owner/name"
	ti.CharLimit = 200
	ti.Width = 52

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	m := model{
		ctx:            ctx,
		client:         cfg.Client,
		describe:       cfg.Describe,
		now:            cfg.Now,
		st:             newStyles(cfg.Output, cfg.NoColor || os.Getenv("NO_COLOR") != ""),
		width:          100,
		height:         30,
		input:          ti,
		spin:           sp,
		compareIDs:     make(map[string]repoid.ID),
		compareRepos:   make(map[string]*github.Repo),
		compareErrors:  make(map[string]string),
		compareLoading: make(map[string]bool),
	}

	switch len(cfg.InitialRepos) {
	case 0:
		m.input.Focus()
	case 1:
		id := cfg.InitialRepos[0]
		m.currentID = &id
		m.loadingRepo = true
		m.input.SetValue(id.String())
	default:
		m.activeTab = tabCompare
		id := cfg.InitialRepos[0]
		m.currentID = &id
		for _, rid := range cfg.InitialRepos {
			if len(m.compareOrder) >= maxCompareRepos {
				break
			}
			key := strings.ToLower(rid.String())
			if _, exists := m.compareIDs[key]; exists {
				continue
			}
			m.compareOrder = append(m.compareOrder, key)
			m.compareIDs[key] = rid
			m.compareLoading[key] = true
		}
	}
	return m
}

func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.spin.Tick,
		m.fetchRateLimit(),
	}
	if m.input.Focused() {
		cmds = append(cmds, textinput.Blink)
	}
	if len(m.compareOrder) > 0 {
		for _, key := range m.compareOrder {
			cmds = append(cmds, m.fetchCompareRepo(m.compareIDs[key]))
		}
	} else if m.currentID != nil {
		cmds = append(cmds, m.fetchRepo(*m.currentID))
	}
	return tea.Batch(cmds...)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		w := msg.Width - 18
		if w < 24 {
			w = 24
		}
		if w > 72 {
			w = 72
		}
		m.input.Width = w
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case rateLimitLoadedMsg:
		if msg.err == nil && msg.limits != nil {
			m.rateLimits = msg.limits
		}
		return m, nil

	case repoLoadedMsg:
		m.syncCoreRateLimit()
		if m.currentID == nil || !strings.EqualFold(m.currentID.String(), msg.id.String()) {
			return m, nil
		}
		m.loadingRepo = false
		if msg.err != nil {
			m.errMsg = fmt.Sprintf("%s: %s", msg.id, m.describe(msg.err))
			return m, nil
		}
		m.repo = msg.repo
		m.errMsg = ""
		m.statusMsg = ""
		// If the user switched to Issues while the repo was still loading, fetch issues now.
		if m.activeTab == tabIssues && m.issues == nil && !m.loadingIssues {
			m.loadingIssues = true
			return m, m.fetchIssues(msg.id, msg.repo)
		}
		return m, nil

	case issuesLoadedMsg:
		m.syncCoreRateLimit()
		if m.currentID == nil || !strings.EqualFold(m.currentID.String(), msg.id.String()) {
			return m, nil
		}
		m.loadingIssues = false
		if msg.err != nil {
			m.errMsg = fmt.Sprintf("%s: %s", msg.id, m.describe(msg.err))
			return m, nil
		}
		rep := msg.report
		m.issues = &rep
		m.issueCursor = 0
		m.issueScroll = 0
		m.errMsg = ""
		return m, nil

	case compareLoadedMsg:
		m.syncCoreRateLimit()
		key := strings.ToLower(msg.id.String())
		if _, ok := m.compareIDs[key]; !ok {
			return m, nil
		}
		delete(m.compareLoading, key)
		if msg.err != nil {
			m.compareErrors[key] = m.describe(msg.err)
			delete(m.compareRepos, key)
		} else {
			m.compareRepos[key] = msg.repo
			delete(m.compareErrors, key)
			// Also populate Overview if nothing is loaded there yet.
			if m.repo == nil && m.currentID != nil && strings.EqualFold(m.currentID.String(), msg.id.String()) {
				m.repo = msg.repo
			}
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.input.Focused() {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Always allow Ctrl+C to quit.
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	if m.input.Focused() {
		switch msg.String() {
		case "esc":
			m.input.Blur()
			return m, nil
		case "enter":
			return m.submitInput()
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "/", "i":
		m.errMsg = ""
		m.statusMsg = ""
		if m.activeTab == tabCompare {
			m.input.SetValue("")
		}
		return m, m.input.Focus()
	case "1":
		return m.switchTab(tabOverview)
	case "2":
		return m.switchTab(tabIssues)
	case "3":
		return m.switchTab(tabCompare)
	case "tab", "right", "l":
		if m.activeTab == tabCompare && (msg.String() == "right" || msg.String() == "l") {
			if len(m.compareOrder) > 0 && m.compareCursor < len(m.compareOrder)-1 {
				m.compareCursor++
			}
			return m, nil
		}
		return m.switchTab((m.activeTab + 1) % 3)
	case "shift+tab", "left", "h":
		if m.activeTab == tabCompare && (msg.String() == "left" || msg.String() == "h") {
			if m.compareCursor > 0 {
				m.compareCursor--
			}
			return m, nil
		}
		return m.switchTab((m.activeTab + 2) % 3)
	case "up", "k":
		if m.activeTab == tabIssues && m.issueCursor > 0 {
			m.issueCursor--
			if m.issueCursor < m.issueScroll {
				m.issueScroll = m.issueCursor
			}
		}
		return m, nil
	case "down", "j":
		if m.activeTab == tabIssues && m.issues != nil && m.issueCursor < len(m.issues.Issues)-1 {
			m.issueCursor++
			vis := m.visibleIssueRows()
			if m.issueCursor >= m.issueScroll+vis {
				m.issueScroll = m.issueCursor - vis + 1
			}
		}
		return m, nil
	case "c":
		return m.addCurrentToCompare()
	case "d", "backspace":
		if m.activeTab == tabCompare && len(m.compareOrder) > 0 {
			return m.removeSelectedCompare()
		}
		return m, nil
	case "x":
		if m.activeTab == tabCompare && len(m.compareOrder) > 0 {
			m.compareOrder = nil
			m.compareIDs = make(map[string]repoid.ID)
			m.compareRepos = make(map[string]*github.Repo)
			m.compareErrors = make(map[string]string)
			m.compareLoading = make(map[string]bool)
			m.compareCursor = 0
			m.statusMsg = "Cleared compare list."
		}
		return m, nil
	case "r":
		return m.refresh()
	}
	return m, nil
}

func (m model) switchTab(t tab) (tea.Model, tea.Cmd) {
	m.activeTab = t
	m.statusMsg = ""
	if t == tabIssues && m.currentID != nil && m.repo != nil && m.issues == nil && !m.loadingIssues {
		m.loadingIssues = true
		return m, m.fetchIssues(*m.currentID, m.repo)
	}
	return m, nil
}

func (m model) submitInput() (tea.Model, tea.Cmd) {
	raw := strings.TrimSpace(m.input.Value())
	if raw == "" {
		m.input.Blur()
		return m, nil
	}

	if m.activeTab == tabCompare {
		// Allow adding one or more space-separated repos.
		fields := strings.Fields(raw)
		var cmds []tea.Cmd
		added := 0
		for _, f := range fields {
			id, err := repoid.Parse(f)
			if err != nil {
				m.errMsg = m.describe(err)
				return m, nil
			}
			key := strings.ToLower(id.String())
			if _, exists := m.compareIDs[key]; exists {
				continue
			}
			if len(m.compareOrder) >= maxCompareRepos {
				m.errMsg = fmt.Sprintf("compare supports at most %d repositories", maxCompareRepos)
				break
			}
			m.compareOrder = append(m.compareOrder, key)
			m.compareIDs[key] = id
			m.compareLoading[key] = true
			cmds = append(cmds, m.fetchCompareRepo(id))
			added++
		}
		m.input.SetValue("")
		m.input.Blur()
		if added > 0 {
			m.errMsg = ""
			m.statusMsg = fmt.Sprintf("Added %d repository to compare.", added)
			if added > 1 {
				m.statusMsg = fmt.Sprintf("Added %d repositories to compare.", added)
			}
		}
		return m, tea.Batch(cmds...)
	}

	id, err := repoid.Parse(raw)
	if err != nil {
		m.errMsg = m.describe(err)
		return m, nil
	}
	m.input.SetValue(id.String())
	m.input.Blur()
	m.currentID = &id
	m.repo = nil
	m.issues = nil
	m.issueCursor = 0
	m.issueScroll = 0
	m.errMsg = ""
	m.statusMsg = ""
	m.loadingRepo = true
	m.loadingIssues = false
	return m, m.fetchRepo(id)
}

func (m model) addCurrentToCompare() (tea.Model, tea.Cmd) {
	if m.currentID == nil || m.repo == nil {
		m.statusMsg = "Load a repository first before adding it to Compare."
		return m, nil
	}
	key := strings.ToLower(m.currentID.String())
	if _, exists := m.compareIDs[key]; exists {
		m.statusMsg = fmt.Sprintf("%s is already in Compare.", m.repo.FullName)
		return m, nil
	}
	if len(m.compareOrder) >= maxCompareRepos {
		m.errMsg = fmt.Sprintf("compare supports at most %d repositories", maxCompareRepos)
		return m, nil
	}
	m.compareOrder = append(m.compareOrder, key)
	m.compareIDs[key] = *m.currentID
	m.compareRepos[key] = m.repo
	m.statusMsg = fmt.Sprintf("Added %s to Compare (%d total).", m.repo.FullName, len(m.compareOrder))
	return m, nil
}

func (m model) removeSelectedCompare() (tea.Model, tea.Cmd) {
	idx := m.compareCursor
	if idx < 0 || idx >= len(m.compareOrder) {
		return m, nil
	}
	key := m.compareOrder[idx]
	name := m.compareIDs[key].String()
	m.compareOrder = append(m.compareOrder[:idx], m.compareOrder[idx+1:]...)
	delete(m.compareIDs, key)
	delete(m.compareRepos, key)
	delete(m.compareErrors, key)
	delete(m.compareLoading, key)
	if m.compareCursor >= len(m.compareOrder) && m.compareCursor > 0 {
		m.compareCursor--
	}
	m.statusMsg = fmt.Sprintf("Removed %s from Compare.", name)
	return m, nil
}

func (m model) refresh() (tea.Model, tea.Cmd) {
	m.errMsg = ""
	m.statusMsg = ""
	cmds := []tea.Cmd{m.fetchRateLimit()}
	switch m.activeTab {
	case tabOverview:
		if m.currentID != nil {
			m.loadingRepo = true
			m.issues = nil
			cmds = append(cmds, m.fetchRepo(*m.currentID))
		}
	case tabIssues:
		if m.currentID != nil {
			if m.repo != nil {
				m.loadingIssues = true
				cmds = append(cmds, m.fetchIssues(*m.currentID, m.repo))
			} else {
				m.loadingRepo = true
				cmds = append(cmds, m.fetchRepo(*m.currentID))
			}
		}
	case tabCompare:
		for _, key := range m.compareOrder {
			m.compareLoading[key] = true
			cmds = append(cmds, m.fetchCompareRepo(m.compareIDs[key]))
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) syncCoreRateLimit() {
	rl := m.client.LastCoreRateLimit()
	if rl == nil {
		return
	}
	if m.rateLimits == nil {
		m.rateLimits = &github.RateLimits{Core: *rl}
	} else {
		m.rateLimits.Core = *rl
	}
}

func (m model) visibleIssueRows() int {
	// Reserve space for header, input, tabs, issue summary, selected footer, and status bar.
	rows := m.height - 17
	if rows < 5 {
		return 5
	}
	return rows
}

func (m model) isBusy() bool {
	return m.loadingRepo || m.loadingIssues || len(m.compareLoading) > 0
}

// --- commands ---

func (m model) fetchRepo(id repoid.ID) tea.Cmd {
	return func() tea.Msg {
		r, err := m.client.GetRepo(m.ctx, id.Owner, id.Name)
		return repoLoadedMsg{id: id, repo: r, err: err}
	}
}

func (m model) fetchIssues(id repoid.ID, repo *github.Repo) tea.Cmd {
	return func() tea.Msg {
		rep, err := insights.Issues(m.ctx, m.client, id, repo, defaultIssueLimit, m.describe)
		return issuesLoadedMsg{id: id, report: rep, err: err}
	}
}

func (m model) fetchCompareRepo(id repoid.ID) tea.Cmd {
	return func() tea.Msg {
		r, err := m.client.GetRepo(m.ctx, id.Owner, id.Name)
		return compareLoadedMsg{id: id, repo: r, err: err}
	}
}

func (m model) fetchRateLimit() tea.Cmd {
	return func() tea.Msg {
		rl, err := m.client.GetRateLimit(m.ctx)
		return rateLimitLoadedMsg{limits: rl, err: err}
	}
}
