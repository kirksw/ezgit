package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/kirksw/ezgit/internal/github"
)

// Action represents what should happen with the selected repo.
type Action int

const (
	ActionClone Action = iota
	ActionOpen
)

var (
	stCursor      = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
	stName        = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	stNameActive  = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
	stDesc        = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	stMarkerLocal = lipgloss.NewStyle().Foreground(lipgloss.Color("119"))
	stMarkerOpen  = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	stTitle       = lipgloss.NewStyle().Foreground(lipgloss.Color("229")).Bold(true)
	stMeta        = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	stMuted       = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	stCreate      = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	stPaneTitle   = lipgloss.NewStyle().Foreground(lipgloss.Color("223")).Bold(true)
)

// repoListModel is a minimal fixed-height selection list. It renders a
// window around the cursor so the view never changes size or pages while
// items are filtered.
type repoListModel struct {
	items   []repoItem
	cursor  int
	offset  int
	rows    int
	width   int
	pending bool
}

func (l *repoListModel) SetItems(items []repoItem) {
	l.items = items
	l.cursor = 0
	l.offset = 0
}

func (l *repoListModel) ResetSelected() {
	l.cursor = 0
	l.offset = 0
}

func (l repoListModel) Items() []repoItem { return l.items }

func (l repoListModel) SelectedItem() (repoItem, bool) {
	if len(l.items) == 0 || l.cursor < 0 || l.cursor >= len(l.items) {
		return repoItem{}, false
	}
	return l.items[l.cursor], true
}

func (l *repoListModel) CursorUp() {
	if len(l.items) == 0 {
		return
	}
	if l.cursor > 0 {
		l.cursor--
	} else {
		l.cursor = len(l.items) - 1
	}
	l.scroll()
}

func (l *repoListModel) CursorDown() {
	if len(l.items) == 0 {
		return
	}
	if l.cursor < len(l.items)-1 {
		l.cursor++
	} else {
		l.cursor = 0
	}
	l.scroll()
}

func (l *repoListModel) scroll() {
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.rows > 0 && l.cursor >= l.offset+l.rows {
		l.offset = l.cursor - l.rows + 1
	}
	if l.offset < 0 {
		l.offset = 0
	}
}

func (l repoListModel) View() string {
	if l.rows <= 0 {
		return ""
	}

	var lines []string
	if len(l.items) == 0 {
		lines = append(lines, stMuted.Render("No matches"))
	} else {
		end := l.offset + l.rows
		if end > len(l.items) {
			end = len(l.items)
		}
		for i := l.offset; i < end; i++ {
			lines = append(lines, l.renderRow(l.items[i], i == l.cursor))
		}
	}
	for len(lines) < l.rows {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (l repoListModel) renderRow(item repoItem, selected bool) string {
	marker, style := "remote", stMeta
	switch {
	case item.IsOpen:
		marker, style = "open", stMarkerOpen
	case item.IsLocal:
		marker, style = "local", stMarkerLocal
	case l.pending:
		marker = ""
	}
	if l.width < 14 {
		marker = ""
	}
	width := max(1, l.width-3-len(marker))
	name := truncateDisplayWidth(item.FullName, width)
	padding := strings.Repeat(" ", width-lipgloss.Width(name)+1)
	if selected {
		return lipgloss.NewStyle().Bold(true).Reverse(true).Render("❯ " + name + padding + marker)
	}
	return "  " + stName.Render(name) + padding + style.Render(marker)
}

type repoItem struct {
	github.Repo
	Owner   string
	IsLocal bool
	IsOpen  bool
}

type searchableRepo struct {
	repo             github.Repo
	owner            string
	nameLower        string
	fullNameLower    string
	descriptionLower string
}

func (i repoItem) FilterValue() string {
	return fmt.Sprintf("%s %s %s", i.Name, i.FullName, i.Description)
}

// FuzzySearchResult holds the outcome of the fuzzy search TUI.
type FuzzySearchResult struct {
	Repo             *github.Repo
	Worktree         bool
	Action           Action
	SelectedWorktree string
	CreateWorktree   bool
	WorktreeBase     string
}

type RepoWorktreeLoader func(repo github.Repo) ([]string, error)

type page int

const (
	pageMain page = iota
	pageSettings
)

type LocalRepos struct {
	Repos     map[string]bool
	Worktrees RepoWorktreeLoader
}

type OpenSessions struct {
	Repos     map[string]bool
	Worktrees map[string]map[string]bool
}

type model struct {
	loadLocal    func() LocalRepos
	loadSessions func() OpenSessions
	recent       map[string]int

	searchableRepos    []searchableRepo
	repoList           repoListModel
	textinput          textinput.Model
	quitting           bool
	selected           *github.Repo
	worktree           bool
	localOnly          bool
	filterIndex        int
	localRepos         map[string]bool
	openedRepos        map[string]bool
	openedWorktrees    map[string]map[string]bool
	openMode           bool
	repoWorktrees      map[string][]string
	worktreeLoader     RepoWorktreeLoader
	loadedWorktrees    map[string]bool
	worktreeSelection  map[string]int
	focusWorktreePane  bool
	creatingWorktree   bool
	worktreeInput      textinput.Model
	worktreeInputHint  string
	selectedWorktree   string
	createWorktree     bool
	createWorktreeBase string
	currentPage        page
	settingsIndex      int
	width              int
	height             int
	lastInput          string
	allowLocalToggle   bool
	allowSettingsPage  bool
}

func buildSearchableRepos(repos []github.Repo) []searchableRepo {
	searchable := make([]searchableRepo, 0, len(repos))
	for _, repo := range repos {
		owner := ""
		if parts := strings.Split(repo.FullName, "/"); len(parts) == 2 {
			owner = parts[0]
		}

		searchable = append(searchable, searchableRepo{
			repo:             repo,
			owner:            owner,
			nameLower:        strings.ToLower(repo.Name),
			fullNameLower:    strings.ToLower(repo.FullName),
			descriptionLower: strings.ToLower(repo.Description),
		})
	}

	return searchable
}

func newModel(repos []github.Repo, worktree bool, localRepos map[string]bool, openMode bool) model {
	return newModelWithControls(repos, worktree, localRepos, openMode, true, true)
}

func newModelWithControls(
	repos []github.Repo,
	worktree bool,
	localRepos map[string]bool,
	openMode bool,
	allowLocalToggle bool,
	allowSettingsPage bool,
) model {
	ti := textinput.New()
	ti.Placeholder = "Search repos..."
	ti.Prompt = "❯ "
	ti.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
	ti.Focus()
	ti.CharLimit = 156
	ti.Width = 60

	l := repoListModel{rows: 8, width: 76}

	m := model{
		searchableRepos:   buildSearchableRepos(repos),
		textinput:         ti,
		repoList:          l,
		worktree:          worktree,
		localRepos:        localRepos,
		openedRepos:       map[string]bool{},
		openedWorktrees:   map[string]map[string]bool{},
		repoWorktrees:     map[string][]string{},
		loadedWorktrees:   map[string]bool{},
		worktreeSelection: map[string]int{},
		openMode:          openMode,
		localOnly:         false,
		filterIndex:       0,
		currentPage:       pageMain,
		settingsIndex:     0,
		width:             80,
		height:            24,
		allowLocalToggle:  allowLocalToggle,
		allowSettingsPage: allowSettingsPage,
	}

	wtInput := textinput.New()
	wtInput.Placeholder = "new-worktree[:base]"
	wtInput.CharLimit = 256
	wtInput.Width = 40
	m.worktreeInput = wtInput

	l.SetItems(m.filterRepos(""))
	m.repoList = l

	return m
}

func normalizeWorktreeNames(worktrees []string) []string {
	if len(worktrees) == 0 {
		return nil
	}

	normalized := make([]string, 0, len(worktrees))
	seen := make(map[string]struct{}, len(worktrees))
	for _, worktree := range worktrees {
		trimmed := strings.TrimSpace(worktree)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		normalized = append(normalized, trimmed)
	}

	return normalized
}

func (m *model) ensureRepoWorktreesLoaded(repo *github.Repo) {
	if !m.openMode || repo == nil || m.worktreeLoader == nil {
		return
	}
	repoFullName := strings.TrimSpace(repo.FullName)
	if repoFullName == "" || !m.localRepos[repoFullName] {
		return
	}
	if m.loadedWorktrees[repoFullName] {
		return
	}

	m.loadedWorktrees[repoFullName] = true
	worktrees, err := m.worktreeLoader(*repo)
	if err != nil {
		m.repoWorktrees[repoFullName] = nil
		return
	}
	m.repoWorktrees[repoFullName] = normalizeWorktreeNames(worktrees)
}

func (m *model) ensureSelectedRepoWorktreesLoaded() {
	m.ensureRepoWorktreesLoaded(m.selectedRepoFromList())
}

// defaultWorktreeIndex finds the default-branch worktree in options, falling
// back to main, then master, then the first option.
func defaultWorktreeIndex(options []string, defaultBranch string) int {
	prefer := make([]string, 0, 3)
	if b := strings.TrimSpace(defaultBranch); b != "" {
		prefer = append(prefer, b)
	}
	prefer = append(prefer, "main", "master")
	for _, branch := range prefer {
		for i, opt := range options {
			if opt == branch {
				return i
			}
		}
	}
	return 0
}

// worktreeCursor returns the selected worktree index for a repo, seeding it
// to the default branch when unset or out of bounds.
func (m *model) worktreeCursor(repo *github.Repo, options []string) int {
	if len(options) == 0 {
		return 0
	}
	if idx, ok := m.worktreeSelection[repo.FullName]; ok && idx >= 0 && idx < len(options) {
		return idx
	}
	idx := defaultWorktreeIndex(options, repo.DefaultBranch)
	m.worktreeSelection[repo.FullName] = idx
	return idx
}

func (m model) currentFilterLabel() string {
	switch m.filterIndex {
	case 1:
		return "local"
	case 2:
		return "opened"
	default:
		return "all"
	}
}

func (m *model) cycleFilter() {
	m.filterIndex = (m.filterIndex + 1) % 3
	m.localOnly = m.filterIndex == 1
	m.repoList.SetItems(m.filterRepos(m.textinput.Value()))
	m.repoList.ResetSelected()
}

func (m model) selectedRepoFromList() *github.Repo {
	if item, ok := m.repoList.SelectedItem(); ok {
		repo := item.Repo
		return &repo
	}
	return nil
}

func (m model) worktreeOptionsForRepo(repo *github.Repo) []string {
	options := make([]string, 0)
	if repo == nil {
		options = append(options, "+ Create new worktree")
		return options
	}
	for _, wt := range m.repoWorktrees[repo.FullName] {
		trimmed := strings.TrimSpace(wt)
		if trimmed == "" {
			continue
		}
		options = append(options, trimmed)
	}
	options = append(options, "+ Create new worktree")
	return options
}

func parseWorktreeInlineInput(input string) (name string, base string) {
	value := strings.TrimSpace(input)
	if value == "" {
		return "", ""
	}
	parts := strings.SplitN(value, ":", 2)
	name = strings.TrimSpace(parts[0])
	if len(parts) == 2 {
		base = strings.TrimSpace(parts[1])
	}
	return name, base
}

func (m model) Init() tea.Cmd {
	if m.loadLocal == nil {
		return textinput.Blink
	}
	return tea.Batch(textinput.Blink, func() tea.Msg { return m.loadLocal() }, func() tea.Msg { return m.loadSessions() })
}

func (m *model) refreshStatus() {
	// Keep the highlighted repo on the same row, even if discovery changes its rank.
	old, ok := m.repoList.SelectedItem()
	items := m.filterRepos(m.textinput.Value())
	if ok {
		for i, item := range items {
			if item.FullName == old.FullName {
				target := min(m.repoList.cursor, len(items)-1)
				items = slices.Delete(items, i, i+1)
				m.repoList.items = slices.Insert(items, target, item)
				m.repoList.cursor = target
				m.repoList.scroll()
				return
			}
		}
	}
	m.repoList.SetItems(items)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case LocalRepos:
		m.localRepos, m.worktreeLoader = msg.Repos, msg.Worktrees
		m.loadLocal = nil
		m.repoList.pending = false
		m.refreshStatus()
		if m.focusWorktreePane {
			m.ensureSelectedRepoWorktreesLoaded()
		}
		return m, nil
	case OpenSessions:
		m.openedRepos, m.openedWorktrees = msg.Repos, msg.Worktrees
		m.loadSessions = nil
		m.refreshStatus()
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.repoList.width = max(1, m.width-2)
		m.repoList.rows = max(1, m.height-6)
		m.repoList.scroll()
		m.textinput.Width = max(1, msg.Width-4)
		m.worktreeInput.Width = max(1, msg.Width-4)
		return m, nil

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			m.selected = nil
			m.quitting = true
			return m, tea.Quit
		}

		if m.currentPage == pageMain {
			if m.creatingWorktree {
				switch msg.Type {
				case tea.KeyEsc:
					m.creatingWorktree = false
					m.worktreeInputHint = ""
					m.worktreeInput.Blur()
					return m, nil
				case tea.KeyEnter:
					name, base := parseWorktreeInlineInput(m.worktreeInput.Value())
					if name == "" {
						m.worktreeInputHint = "Enter worktree name or name:base"
						return m, nil
					}
					repo := m.selectedRepoFromList()
					if repo == nil {
						m.worktreeInputHint = "Select a repository first"
						return m, nil
					}
					m.selected = repo
					m.selectedWorktree = name
					m.createWorktree = true
					m.createWorktreeBase = base
					m.quitting = true
					return m, tea.Quit
				default:
					var cmd tea.Cmd
					m.worktreeInput, cmd = m.worktreeInput.Update(msg)
					return m, cmd
				}
			}
			if m.focusWorktreePane && m.loadLocal != nil && msg.Type == tea.KeyEnter {
				return m, nil
			}
			switch msg.Type {
			case tea.KeyEsc:
				m.quitting = true
				return m, tea.Quit

			case tea.KeyEnter:
				if m.openMode && m.focusWorktreePane {
					repo := m.selectedRepoFromList()
					if repo == nil {
						return m, nil
					}
					options := m.worktreeOptionsForRepo(repo)
					idx := m.worktreeCursor(repo, options)
					selected := options[idx]
					if selected == "+ Create new worktree" {
						m.creatingWorktree = true
						m.worktreeInputHint = ""
						m.worktreeInput.SetValue("")
						m.worktreeInput.Focus()
						return m, nil
					}

					m.selected = repo
					m.selectedWorktree = selected
					m.quitting = true
					return m, tea.Quit
				}

				if item, ok := m.repoList.SelectedItem(); ok {
					m.selected = &item.Repo
					m.selectedWorktree = ""
					m.quitting = true
					return m, tea.Quit
				}

			case tea.KeyTab:
				if !m.allowLocalToggle {
					return m, nil
				}
				m.focusWorktreePane = false
				m.cycleFilter()
				return m, nil

			case tea.KeyDown, tea.KeyCtrlN:
				if m.openMode && m.focusWorktreePane {
					repo := m.selectedRepoFromList()
					if repo != nil {
						options := m.worktreeOptionsForRepo(repo)
						idx := m.worktreeCursor(repo, options)
						m.worktreeSelection[repo.FullName] = (idx + 1) % len(options)
					}
				} else {
					m.repoList.CursorDown()
				}

			case tea.KeyUp, tea.KeyCtrlP:
				if m.openMode && m.focusWorktreePane {
					repo := m.selectedRepoFromList()
					if repo != nil {
						options := m.worktreeOptionsForRepo(repo)
						idx := m.worktreeCursor(repo, options)
						m.worktreeSelection[repo.FullName] = (idx - 1 + len(options)) % len(options)
					}
				} else {
					m.repoList.CursorUp()
				}

			case tea.KeyRight:
				if m.openMode && m.selectedRepoFromList() != nil {
					m.focusWorktreePane = true
					m.ensureSelectedRepoWorktreesLoaded()
					return m, nil
				}

			case tea.KeyLeft:
				if m.openMode {
					m.focusWorktreePane = false
					return m, nil
				}

			case tea.KeyCtrlS:
				if !m.allowSettingsPage {
					return m, nil
				}
				m.focusWorktreePane = false
				m.currentPage = pageSettings
				return m, nil
			}
		} else {
			switch msg.Type {
			case tea.KeyEsc:
				m.quitting = true
				return m, tea.Quit

			case tea.KeyCtrlS:
				m.currentPage = pageMain
				return m, nil

			case tea.KeyEnter:
				m.currentPage = pageMain
				return m, nil

			case tea.KeyDown, tea.KeyCtrlN:
				m.settingsIndex = (m.settingsIndex + 1) % 2

			case tea.KeyUp, tea.KeyCtrlP:
				m.settingsIndex = (m.settingsIndex - 1 + 2) % 2

			case tea.KeySpace:
				if m.settingsIndex == 0 {
					m.worktree = !m.worktree
				} else {
					m.openMode = !m.openMode
					m.localOnly = m.openMode
					m.repoList.SetItems(m.filterRepos(m.textinput.Value()))
					m.repoList.ResetSelected()
				}
				return m, nil
			}
		}
	}

	if m.currentPage == pageMain && m.creatingWorktree {
		input, cmd := m.worktreeInput.Update(msg)
		m.worktreeInput = input
		return m, cmd
	}

	ti, cmd := m.textinput.Update(msg)
	m.textinput = ti

	if current := m.textinput.Value(); current != m.lastInput {
		m.focusWorktreePane = false
		m.lastInput = current
		m.repoList.SetItems(m.filterRepos(current))
		m.repoList.ResetSelected()
	}

	return m, cmd
}

func (m model) View() string {
	if m.quitting {
		return ""
	}

	switch m.currentPage {
	case pageSettings:
		return m.renderSettingsPage()
	default:
		return m.renderMainPage()
	}
}

func (m model) renderMainPage() string {
	width := max(1, m.width-2)
	if repo := m.selectedRepoFromList(); repo != nil && m.openMode && m.focusWorktreePane {
		return stTitle.Render(truncateDisplayWidth(repo.FullName, width)) + "\n\n" + m.renderWorktreePane() + "\n" + stMeta.Render(truncateDisplayWidth(m.footerKeys(), width))
	}
	count := len(m.repoList.items)
	word := "repos"
	if count == 1 {
		word = "repo"
	}
	meta := fmt.Sprintf("%d %s · %s", count, word, m.currentFilterLabel())
	if m.loadLocal != nil || m.loadSessions != nil {
		meta += " · checking…"
	}
	input := m.textinput
	if width-lipgloss.Width(meta) < 20 {
		meta = m.currentFilterLabel()
	}
	input.Width = max(1, width-lipgloss.Width(meta)-5)
	input.SetCursor(input.Position())
	header := ansi.Truncate(input.View(), width, "")
	if pad := width - lipgloss.Width(header) - lipgloss.Width(meta); pad > 0 {
		header += strings.Repeat(" ", pad) + stMeta.Render(meta)
	}
	detail := ""
	if repo := m.selectedRepoFromList(); repo != nil {
		desc := strings.Join(strings.Fields(repo.Description), " ")
		detail = stDesc.Render(truncateDisplayWidth(desc, width))
	}
	rule := stMuted.Render(strings.Repeat("─", width))
	list := m.repoList
	if count == 0 && ((m.filterIndex == 1 && m.loadLocal != nil) || (m.filterIndex == 2 && m.loadSessions != nil)) {
		return header + "\n" + rule + "\nChecking repositories…"
	}
	return strings.Join([]string{header, rule, list.View(), rule, detail, stMeta.Render(truncateDisplayWidth(m.footerKeys(), width))}, "\n")
}

func (m model) footerKeys() string {
	if m.creatingWorktree {
		return strings.Join([]string{"enter create", "esc cancel"}, "  ·  ")
	}
	if m.focusWorktreePane {
		return "← back  ·  enter select  ·  esc cancel"
	}
	keys := []string{"enter " + m.enterVerb()}
	if m.allowLocalToggle {
		keys = append(keys, "tab scope")
	}

	if m.openMode {
		keys = append(keys, "→ worktrees")
	}
	if lipgloss.Width(strings.Join(keys, "  ·  "))+lipgloss.Width("  ·  ↑/↓ move  ·  esc cancel") <= m.width-2 {
		keys = append(keys, "↑/↓ move")
	}
	keys = append(keys, "esc cancel")
	if lipgloss.Width(strings.Join(keys, "  ·  ")) > m.width-2 {
		return strings.Join(keys, "  ")
	}
	return strings.Join(keys, "  ·  ")
}

func (m model) enterVerb() string {
	if m.openMode || m.localOnly {
		return "open"
	}
	return "clone"
}

func (m model) renderWorktreePane() string {
	var b strings.Builder
	b.WriteString(stPaneTitle.Render("Worktrees"))
	b.WriteString("\n")

	repo := m.selectedRepoFromList()
	if repo == nil {
		b.WriteString(stMuted.Render("Select a repository"))
		return b.String()
	}

	if m.loadLocal != nil {
		return "Checking local checkout…"
	}
	options := m.worktreeOptionsForRepo(repo)
	if len(options) == 1 && options[0] == "+ Create new worktree" {
		b.WriteString(stMuted.Render("No worktrees"))
		b.WriteString("\n\n")
	}

	idx := m.worktreeCursor(repo, options)

	maxVisible := max(1, min(8, m.height-11))
	start, end := featurePromptVisibleRange(len(options), idx, min(maxVisible, len(options)))
	for i := start; i < end; i++ {
		option := options[i]
		isSelected := m.focusWorktreePane && i == idx
		isCreate := option == "+ Create new worktree"

		var line string
		if isCreate {
			label := "+ new worktree"
			if isSelected {
				line = stCursor.Render("❯ ") + stCreate.Render(label)
			} else {
				line = "  " + stCreate.Render(label)
			}
		} else {
			label := option
			if openedByRepo, ok := m.openedWorktrees[repo.FullName]; ok && openedByRepo[option] {
				label = option + " " + stMarkerOpen.Render("· open")
			}
			if isSelected {
				line = stCursor.Render("❯ ") + stNameActive.Render(label)
			} else {
				line = "  " + stName.Render(label)
			}
		}
		b.WriteString(ansi.Truncate(line, max(1, m.width-2), "…"))
		b.WriteString("\n")
	}

	if len(options) > maxVisible {
		b.WriteString("\n")
		if start > 0 {
			b.WriteString(stMuted.Render(fmt.Sprintf("  ↑ %d more", start)))
			b.WriteString("\n")
		}
		if end < len(options) {
			b.WriteString(stMuted.Render(fmt.Sprintf("  ↓ %d more", len(options)-end)))
			b.WriteString("\n")
		}
	}

	if m.creatingWorktree {
		b.WriteString("\n")
		b.WriteString(m.worktreeInput.View())
		b.WriteString("\n")
		b.WriteString(stMuted.Render("name[:base]"))
		if strings.TrimSpace(m.worktreeInputHint) != "" {
			b.WriteString("  ")
			b.WriteString(stMuted.Render(m.worktreeInputHint))
		}
	}

	return b.String()
}

func (m model) renderSettingsPage() string {
	headerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("228")).
		Bold(true)

	instructionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241")).
		Italic(true)

	cursorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("205")).
		Bold(true)

	normalStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("252"))

	toggleOnStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("120")).
		Bold(true)
	toggleOffStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241"))

	var b strings.Builder

	b.WriteString(headerStyle.Render("Settings"))
	b.WriteString("\n\n")

	options := []struct {
		name    string
		checked bool
	}{
		{"Worktree mode", m.worktree},
		{"Open mode", m.openMode},
	}

	for i, opt := range options {
		prefix := "  "
		if i == m.settingsIndex {
			prefix = cursorStyle.Render("▶ ")
		}

		checkbox := "[ ]"
		if opt.checked {
			checkbox = toggleOnStyle.Render("[✓]")
		} else {
			checkbox = toggleOffStyle.Render("[ ]")
		}

		b.WriteString(prefix)
		b.WriteString(checkbox)
		b.WriteString(" ")
		b.WriteString(normalStyle.Render(opt.name))
		b.WriteString("\n")
	}

	b.WriteString("\n\n")

	var instructions []string
	instructions = append(instructions, "up/down: navigate")
	instructions = append(instructions, "space: toggle option")
	instructions = append(instructions, "enter/ctrl+s: back to repos")
	instructions = append(instructions, "esc: cancel")
	b.WriteString(instructionStyle.Render(strings.Join(instructions, " | ")))

	return b.String()
}

func (m model) filterRepos(query string) []repoItem {
	query = strings.ToLower(query)
	items := make([]repoItem, 0, len(m.searchableRepos))
	for _, searchable := range m.searchableRepos {
		repo := searchable.repo
		switch m.filterIndex {
		case 1:
			if !m.localRepos[repo.FullName] {
				continue
			}
		case 2:
			if !m.openedRepos[repo.FullName] {
				continue
			}
		}
		if m.localOnly && !m.localRepos[repo.FullName] {
			continue
		}
		if query != "" {
			if !strings.Contains(searchable.nameLower, query) &&
				!strings.Contains(searchable.fullNameLower, query) &&
				!strings.Contains(searchable.descriptionLower, query) {
				continue
			}
		}
		items = append(items, repoItem{
			Repo:    repo,
			Owner:   searchable.owner,
			IsLocal: m.localRepos[repo.FullName],
			IsOpen:  m.openedRepos[repo.FullName],
		})
	}
	if m.openMode && query == "" && (len(m.localRepos)+len(m.openedRepos)+len(m.recent) > 0) {
		slices.SortStableFunc(items, func(a, b repoItem) int { return m.rank(a) - m.rank(b) })
	}
	return items
}

func (m model) rank(item repoItem) int {
	if item.IsOpen {
		return 0
	}
	if n := m.recent[item.FullName]; n > 0 && (m.loadLocal != nil || item.IsLocal) {
		return n
	}
	if item.IsLocal {
		return len(m.recent) + 1
	}
	return len(m.recent) + 2
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

type featurePromptStep int

const (
	featurePromptStepCreate featurePromptStep = iota
	featurePromptStepBase
	featurePromptStepName
)

type featurePromptModel struct {
	step           featurePromptStep
	options        []string
	optionIndex    int
	baseBranches   []string
	baseIndex      int
	width          int
	height         int
	defaultBranch  string
	createFeature  bool
	selectedBase   string
	featureName    string
	featureInput   textinput.Model
	validationHint string
	quitting       bool
	cancelled      bool
}

func normalizeBranchesForFeaturePrompt(branches []string, defaultBranch string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(branches)+1)

	defaultBranch = strings.TrimSpace(defaultBranch)
	if defaultBranch != "" {
		seen[defaultBranch] = struct{}{}
		out = append(out, defaultBranch)
	}

	for _, branch := range branches {
		branch = strings.TrimSpace(strings.TrimPrefix(branch, "origin/"))
		if branch == "" {
			continue
		}
		if _, ok := seen[branch]; ok {
			continue
		}
		seen[branch] = struct{}{}
		out = append(out, branch)
	}

	if len(out) == 0 && defaultBranch != "" {
		out = append(out, defaultBranch)
	}

	return out
}

func newFeaturePromptModel(branches []string, defaultBranch string, askCreate bool) featurePromptModel {
	defaultBranch = strings.TrimSpace(defaultBranch)
	if defaultBranch == "" {
		defaultBranch = "main"
	}

	ti := textinput.New()
	ti.Placeholder = "feature/my-change"
	ti.CharLimit = 128
	ti.Width = 60

	baseBranches := normalizeBranchesForFeaturePrompt(branches, defaultBranch)
	if len(baseBranches) == 0 {
		baseBranches = []string{defaultBranch}
	}
	defaultIndex := 0
	for i, branch := range baseBranches {
		if branch == defaultBranch {
			defaultIndex = i
			break
		}
	}

	step := featurePromptStepBase
	createFeature := true
	options := []string{}
	if askCreate {
		step = featurePromptStepCreate
		createFeature = false
		options = []string{"No custom feature worktree", "Create custom feature worktree"}
	}

	return featurePromptModel{
		step:          step,
		options:       options,
		optionIndex:   0,
		baseBranches:  baseBranches,
		baseIndex:     defaultIndex,
		width:         80,
		height:        20,
		defaultBranch: defaultBranch,
		createFeature: createFeature,
		selectedBase:  baseBranches[defaultIndex],
		featureInput:  ti,
	}
}

func (m featurePromptModel) Init() tea.Cmd {
	return nil
}

func (m featurePromptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if msg.Width > 4 {
			m.featureInput.Width = msg.Width - 4
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			m.cancelled = true
			m.quitting = true
			return m, tea.Quit
		}

		switch m.step {
		case featurePromptStepCreate:
			switch msg.Type {
			case tea.KeyUp, tea.KeyCtrlP:
				m.optionIndex = (m.optionIndex - 1 + len(m.options)) % len(m.options)
			case tea.KeyDown, tea.KeyCtrlN:
				m.optionIndex = (m.optionIndex + 1) % len(m.options)
			case tea.KeyEnter:
				if m.optionIndex == 0 {
					m.createFeature = false
					m.quitting = true
					return m, tea.Quit
				}
				m.createFeature = true
				m.selectedBase = m.baseBranches[m.baseIndex]
				m.step = featurePromptStepBase
				return m, nil
			}

		case featurePromptStepBase:
			switch msg.Type {
			case tea.KeyUp, tea.KeyCtrlP:
				m.baseIndex = (m.baseIndex - 1 + len(m.baseBranches)) % len(m.baseBranches)
			case tea.KeyDown, tea.KeyCtrlN:
				m.baseIndex = (m.baseIndex + 1) % len(m.baseBranches)
			case tea.KeyEnter:
				m.selectedBase = m.baseBranches[m.baseIndex]
				m.step = featurePromptStepName
				m.featureInput.Focus()
				return m, nil
			}

		case featurePromptStepName:
			switch msg.Type {
			case tea.KeyEnter:
				featureName := strings.TrimSpace(m.featureInput.Value())
				if featureName == "" {
					m.validationHint = "Feature worktree name cannot be empty"
					return m, nil
				}
				m.featureName = featureName
				m.validationHint = ""
				m.quitting = true
				return m, tea.Quit
			}
		}
	}

	if m.step == featurePromptStepName {
		ti, cmd := m.featureInput.Update(msg)
		m.featureInput = ti
		return m, cmd
	}

	return m, nil
}

func (m featurePromptModel) View() string {
	if m.quitting {
		return ""
	}

	headerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("228")).
		Bold(true)
	instructionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241")).
		Italic(true)
	cursorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("205")).
		Bold(true)
	normalStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("252"))
	defaultStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("120")).
		Bold(true)
	errorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("196")).
		Bold(true)

	var b strings.Builder
	switch m.step {
	case featurePromptStepCreate:
		b.WriteString(headerStyle.Render("Custom feature worktree"))
		b.WriteString("\n\n")
		for i, option := range m.options {
			prefix := "  "
			if i == m.optionIndex {
				prefix = cursorStyle.Render("▶ ")
			}
			b.WriteString(prefix)
			b.WriteString(normalStyle.Render(option))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(instructionStyle.Render("up/down: navigate | enter: confirm | esc: skip custom feature"))

	case featurePromptStepBase:
		b.WriteString(headerStyle.Render("Select base branch for feature worktree"))
		b.WriteString("\n\n")
		start, end := featurePromptVisibleRange(len(m.baseBranches), m.baseIndex, m.baseListHeight())
		if start > 0 {
			b.WriteString(instructionStyle.Render(fmt.Sprintf("  ... %d above", start)))
			b.WriteString("\n")
		}
		for i := start; i < end; i++ {
			branch := m.baseBranches[i]
			prefix := "  "
			if i == m.baseIndex {
				prefix = cursorStyle.Render("▶ ")
			}
			label := normalStyle.Render(branch)
			if branch == m.defaultBranch {
				label = defaultStyle.Render(branch + " (default)")
			}
			b.WriteString(prefix)
			b.WriteString(label)
			b.WriteString("\n")
		}
		if end < len(m.baseBranches) {
			b.WriteString(instructionStyle.Render(fmt.Sprintf("  ... %d below", len(m.baseBranches)-end)))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(instructionStyle.Render("up/down: navigate | enter: select base | esc: skip custom feature"))

	case featurePromptStepName:
		b.WriteString(headerStyle.Render("Feature worktree name"))
		b.WriteString("\n\n")
		b.WriteString(normalStyle.Render("Base branch: " + m.selectedBase))
		b.WriteString("\n\n")
		b.WriteString(m.featureInput.View())
		b.WriteString("\n")
		if m.validationHint != "" {
			b.WriteString(errorStyle.Render(m.validationHint))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(instructionStyle.Render("type name and enter to confirm | esc: skip custom feature"))
	}

	return b.String()
}

func (m featurePromptModel) baseListHeight() int {
	if len(m.baseBranches) == 0 {
		return 1
	}
	listHeight := m.height - 10
	if listHeight < 4 {
		listHeight = 4
	}
	if listHeight > len(m.baseBranches) {
		listHeight = len(m.baseBranches)
	}
	return listHeight
}

func featurePromptVisibleRange(total int, selected int, visible int) (start int, end int) {
	if total <= 0 {
		return 0, 0
	}
	if visible <= 0 || visible >= total {
		return 0, total
	}
	if selected < 0 {
		selected = 0
	}
	if selected >= total {
		selected = total - 1
	}

	start = selected - (visible / 2)
	if start < 0 {
		start = 0
	}
	end = start + visible
	if end > total {
		end = total
		start = end - visible
	}
	if start < 0 {
		start = 0
	}
	return start, end
}

func runFeatureWorktreePromptModel(m featurePromptModel) (featurePromptModel, error) {
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
	)
	finalModel, err := p.Run()
	if err != nil {
		return featurePromptModel{}, fmt.Errorf("failed to run feature worktree prompt: %w", err)
	}

	final, ok := finalModel.(featurePromptModel)
	if !ok {
		return featurePromptModel{}, fmt.Errorf("unexpected model type")
	}

	return final, nil
}

func RunFeatureWorktreePrompt(branches []string, defaultBranch string) (create bool, featureBranch string, baseBranch string, err error) {
	m := newFeaturePromptModel(branches, defaultBranch, true)
	final, err := runFeatureWorktreePromptModel(m)
	if err != nil {
		return false, "", "", err
	}

	if final.cancelled || !final.createFeature {
		return false, "", "", nil
	}

	return true, strings.TrimSpace(final.featureName), strings.TrimSpace(final.selectedBase), nil
}

func RunCreateWorktreePrompt(branches []string, defaultBranch string) (featureBranch string, baseBranch string, cancelled bool, err error) {
	m := newFeaturePromptModel(branches, defaultBranch, false)
	final, err := runFeatureWorktreePromptModel(m)
	if err != nil {
		return "", "", false, err
	}
	if final.cancelled {
		return "", "", true, nil
	}
	return strings.TrimSpace(final.featureName), strings.TrimSpace(final.selectedBase), false, nil
}

type CloneWorktreeSpec struct {
	Name       string
	BaseBranch string
}

type CloneWorktreePlan struct {
	CreateDefault bool
	CreateReview  bool
	Custom        []CloneWorktreeSpec
}

type cloneWorktreeOptionsModel struct {
	defaultBranch  string
	branches       []string
	cursor         int
	createDefault  bool
	createReview   bool
	customWorktree []CloneWorktreeSpec
	requestAdd     bool
	cancelled      bool
	quitting       bool
}

func newCloneWorktreeOptionsModel(defaultBranch string, branches []string, defaultChecked bool) cloneWorktreeOptionsModel {
	defaultBranch = strings.TrimSpace(defaultBranch)
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	if len(branches) == 0 {
		branches = []string{defaultBranch}
	}
	return cloneWorktreeOptionsModel{
		defaultBranch:  defaultBranch,
		branches:       branches,
		createDefault:  defaultChecked,
		createReview:   defaultChecked,
		customWorktree: make([]CloneWorktreeSpec, 0),
		cursor:         0,
	}
}

func (m cloneWorktreeOptionsModel) optionCount() int {
	return 2 + len(m.customWorktree) + 1
}

func (m cloneWorktreeOptionsModel) customStartIndex() int {
	return 2
}

func (m cloneWorktreeOptionsModel) addRowIndex() int {
	return m.optionCount() - 1
}

func (m cloneWorktreeOptionsModel) Init() tea.Cmd {
	return nil
}

func (m cloneWorktreeOptionsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			m.cancelled = true
			m.quitting = true
			return m, tea.Quit
		case tea.KeyUp, tea.KeyCtrlP:
			m.cursor = (m.cursor - 1 + m.optionCount()) % m.optionCount()
		case tea.KeyDown, tea.KeyCtrlN:
			m.cursor = (m.cursor + 1) % m.optionCount()
		case tea.KeySpace:
			switch m.cursor {
			case 0:
				m.createDefault = !m.createDefault
			case 1:
				m.createReview = !m.createReview
			}
		case tea.KeyEnter:
			if m.cursor == m.addRowIndex() {
				m.requestAdd = true
				m.quitting = true
				return m, tea.Quit
			}

			if m.cursor >= m.customStartIndex() && m.cursor < m.addRowIndex() {
				idx := m.cursor - m.customStartIndex()
				if idx >= 0 && idx < len(m.customWorktree) {
					m.customWorktree = append(m.customWorktree[:idx], m.customWorktree[idx+1:]...)
					if m.cursor >= m.optionCount() {
						m.cursor = m.optionCount() - 1
					}
				}
				return m, nil
			}

			m.quitting = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m cloneWorktreeOptionsModel) View() string {
	if m.quitting {
		return ""
	}

	headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)
	instructionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
	cursorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
	selectedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true)
	normalStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

	var b strings.Builder
	b.WriteString(headerStyle.Render("Clone worktree options"))
	b.WriteString("\n\n")

	renderCheckbox := func(index int, label string, checked bool) {
		prefix := "  "
		if index == m.cursor {
			prefix = cursorStyle.Render("▶ ")
		}
		box := "[ ]"
		if checked {
			box = selectedStyle.Render("[✓]")
		}
		b.WriteString(prefix)
		b.WriteString(box)
		b.WriteString(" ")
		b.WriteString(normalStyle.Render(label))
		b.WriteString("\n")
	}

	renderCheckbox(0, fmt.Sprintf("Default branch worktree (%s)", m.defaultBranch), m.createDefault)
	renderCheckbox(1, fmt.Sprintf("Review worktree (from %s)", m.defaultBranch), m.createReview)

	for i, custom := range m.customWorktree {
		index := m.customStartIndex() + i
		prefix := "  "
		if index == m.cursor {
			prefix = cursorStyle.Render("▶ ")
		}
		label := fmt.Sprintf("Custom worktree: %s (from %s)", custom.Name, custom.BaseBranch)
		b.WriteString(prefix)
		b.WriteString(selectedStyle.Render("[✓]"))
		b.WriteString(" ")
		b.WriteString(normalStyle.Render(label))
		b.WriteString("\n")
	}

	addPrefix := "  "
	if m.cursor == m.addRowIndex() {
		addPrefix = cursorStyle.Render("▶ ")
	}
	b.WriteString(addPrefix)
	b.WriteString(normalStyle.Render("+ Add custom worktree"))
	b.WriteString("\n\n")
	b.WriteString(instructionStyle.Render("up/down: navigate | space: toggle default/review | enter: add/remove/confirm | esc: cancel"))

	return b.String()
}

func RunCloneWorktreePlanPrompt(branches []string, defaultBranch string, defaultChecked bool) (CloneWorktreePlan, bool, error) {
	m := newCloneWorktreeOptionsModel(defaultBranch, branches, defaultChecked)

	for {
		p := tea.NewProgram(m, tea.WithAltScreen())
		finalModel, err := p.Run()
		if err != nil {
			return CloneWorktreePlan{}, false, fmt.Errorf("failed to run clone worktree options prompt: %w", err)
		}

		final, ok := finalModel.(cloneWorktreeOptionsModel)
		if !ok {
			return CloneWorktreePlan{}, false, fmt.Errorf("unexpected model type")
		}

		if final.cancelled {
			return CloneWorktreePlan{}, true, nil
		}

		if !final.requestAdd {
			return CloneWorktreePlan{
				CreateDefault: final.createDefault,
				CreateReview:  final.createReview,
				Custom:        append([]CloneWorktreeSpec(nil), final.customWorktree...),
			}, false, nil
		}

		featureBranch, baseBranch, cancelled, err := RunCreateWorktreePrompt(final.branches, final.defaultBranch)
		if err != nil {
			return CloneWorktreePlan{}, false, err
		}

		final.requestAdd = false
		final.quitting = false

		if !cancelled {
			featureBranch = strings.TrimSpace(featureBranch)
			baseBranch = strings.TrimSpace(baseBranch)
			if baseBranch == "" {
				baseBranch = final.defaultBranch
			}
			if featureBranch != "" && !containsCloneWorktreeSpec(final.customWorktree, featureBranch) {
				final.customWorktree = append(final.customWorktree, CloneWorktreeSpec{Name: featureBranch, BaseBranch: baseBranch})
			}
		}

		m = final
	}
}

func containsCloneWorktreeSpec(list []CloneWorktreeSpec, name string) bool {
	for _, item := range list {
		if item.Name == name {
			return true
		}
	}
	return false
}

func RunCloneWorktreeOptionsPrompt(defaultBranch string) (createDefault bool, createReview bool, addCustom bool, cancelled bool, err error) {
	plan, cancelled, err := RunCloneWorktreePlanPrompt([]string{defaultBranch}, defaultBranch, true)
	if err != nil {
		return true, true, false, false, err
	}
	if cancelled {
		return false, false, false, true, nil
	}
	return plan.CreateDefault, plan.CreateReview, len(plan.Custom) > 0, false, nil
}

func RunFuzzySearch(repos []github.Repo, worktree bool, localRepos map[string]bool, openMode bool) (*FuzzySearchResult, error) {
	p := tea.NewProgram(
		newModel(repos, worktree, localRepos, openMode),
		tea.WithAltScreen(),
	)

	finalModel, err := p.Run()
	if err != nil {
		return nil, fmt.Errorf("failed to run fuzzy search: %w", err)
	}

	m, ok := finalModel.(model)
	if !ok {
		return nil, fmt.Errorf("unexpected model type")
	}

	if m.selected != nil {
		action := ActionClone
		if m.openMode || m.localOnly {
			action = ActionOpen
		}

		return &FuzzySearchResult{
			Repo:             m.selected,
			Worktree:         m.worktree,
			Action:           action,
			SelectedWorktree: "",
		}, nil
	}

	return nil, fmt.Errorf("no repository selected")
}

func RunOpenFuzzySearch(repos []github.Repo, localRepos map[string]bool) (*FuzzySearchResult, error) {
	return RunOpenFuzzySearchWithOpened(repos, localRepos, nil, nil, nil)
}

func RunOpenFuzzySearchWithOpened(repos []github.Repo, localRepos map[string]bool, openedRepos map[string]bool, openedWorktrees map[string]map[string]bool, worktreesByRepo map[string][]string) (*FuzzySearchResult, error) {
	return RunOpenFuzzySearchWithOpenedAndLoader(repos, localRepos, openedRepos, openedWorktrees, worktreesByRepo, nil)
}

func RunRepoPicker(repos []github.Repo, recent []string, local func() LocalRepos, sessions func() OpenSessions) (*FuzzySearchResult, error) {
	m := newModelWithControls(repos, false, nil, true, true, false)
	m.loadLocal, m.loadSessions = local, sessions
	m.repoList.pending = true
	m.recent = make(map[string]int, len(recent))
	for i, name := range recent {
		m.recent[name] = i + 1
	}
	if len(recent) > 0 {
		m.repoList.SetItems(m.filterRepos(""))
	}
	return runOpenPicker(m)
}

func RunOpenFuzzySearchWithOpenedAndLoader(
	repos []github.Repo,
	localRepos map[string]bool,
	openedRepos map[string]bool,
	openedWorktrees map[string]map[string]bool,
	worktreesByRepo map[string][]string,
	worktreeLoader RepoWorktreeLoader,
) (*FuzzySearchResult, error) {
	m := newModelWithControls(repos, false, localRepos, true, true, false)
	if openedRepos != nil {
		m.openedRepos = openedRepos
	}
	if openedWorktrees != nil {
		m.openedWorktrees = openedWorktrees
	}
	if worktreesByRepo != nil {
		for repoFullName, worktrees := range worktreesByRepo {
			m.repoWorktrees[repoFullName] = normalizeWorktreeNames(worktrees)
			m.loadedWorktrees[repoFullName] = true
		}
	}
	m.worktreeLoader = worktreeLoader
	m.repoList.SetItems(m.filterRepos(m.textinput.Value()))
	return runOpenPicker(m)
}

func runOpenPicker(m model) (*FuzzySearchResult, error) {
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
	)

	finalModel, err := p.Run()
	if err != nil {
		return nil, fmt.Errorf("failed to run open fuzzy search: %w", err)
	}

	m, ok := finalModel.(model)
	if !ok {
		return nil, fmt.Errorf("unexpected model type")
	}

	if m.selected != nil {
		return &FuzzySearchResult{
			Repo:             m.selected,
			Worktree:         m.worktree,
			Action:           ActionOpen,
			SelectedWorktree: m.selectedWorktree,
			CreateWorktree:   m.createWorktree,
			WorktreeBase:     m.createWorktreeBase,
		}, nil
	}

	return nil, fmt.Errorf("no repository selected")
}
