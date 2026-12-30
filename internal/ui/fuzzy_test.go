package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kirksw/ezgit/internal/github"
)

func TestTabCyclesAllLocalOpenedFilters(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
		{Name: "bar", FullName: "org/bar"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModel(repos, false, localRepos, false)
	m.openedRepos = map[string]bool{"org/bar": true}

	if m.localOnly {
		t.Fatal("localOnly should start false")
	}
	if m.currentFilterLabel() != "all" {
		t.Fatalf("filter=%q, want all", m.currentFilterLabel())
	}

	tab := tea.KeyMsg{Type: tea.KeyTab}
	updated, _ := m.Update(tab)
	m = updated.(model)

	if !m.localOnly {
		t.Fatal("localOnly should be true after Tab")
	}

	items := m.repoList.Items()
	if len(items) != 1 {
		t.Fatalf("expected 1 item when localOnly=true, got %d", len(items))
	}
	ri := items[0]
	if ri.FullName != "org/foo" {
		t.Fatalf("expected org/foo, got %s", ri.FullName)
	}
	if m.currentFilterLabel() != "local" {
		t.Fatalf("filter=%q, want local", m.currentFilterLabel())
	}

	updated, _ = m.Update(tab)
	m = updated.(model)

	if m.localOnly {
		t.Fatal("localOnly should be false for opened filter")
	}
	if len(m.repoList.Items()) != 1 {
		t.Fatalf("expected 1 item for opened filter, got %d", len(m.repoList.Items()))
	}
	ri = m.repoList.Items()[0]
	if ri.FullName != "org/bar" {
		t.Fatalf("expected opened repo org/bar, got %s", ri.FullName)
	}
	if m.currentFilterLabel() != "opened" {
		t.Fatalf("filter=%q, want opened", m.currentFilterLabel())
	}

	updated, _ = m.Update(tab)
	m = updated.(model)

	if m.localOnly {
		t.Fatal("localOnly should be false after cycling back to all")
	}
	if len(m.repoList.Items()) != 2 {
		t.Fatalf("expected 2 items when localOnly=false, got %d", len(m.repoList.Items()))
	}
	if m.currentFilterLabel() != "all" {
		t.Fatalf("filter=%q, want all", m.currentFilterLabel())
	}
}

func TestCtrlSTogglesPages(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModel(repos, false, localRepos, false)

	if m.currentPage != pageMain {
		t.Fatal("should start on main page")
	}

	ctrlS := tea.KeyMsg{Type: tea.KeyCtrlS}
	updated, _ := m.Update(ctrlS)
	m = updated.(model)

	if m.currentPage != pageSettings {
		t.Fatal("should be on settings page after ctrl+s")
	}

	updated, _ = m.Update(ctrlS)
	m = updated.(model)

	if m.currentPage != pageMain {
		t.Fatal("should be back on main page after ctrl+s")
	}
}

func TestSettingsPageTogglesWorktree(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModel(repos, false, localRepos, false)

	ctrlS := tea.KeyMsg{Type: tea.KeyCtrlS}
	updated, _ := m.Update(ctrlS)
	m = updated.(model)

	if m.settingsIndex != 0 {
		t.Fatalf("settingsIndex should be 0, got %d", m.settingsIndex)
	}

	space := tea.KeyMsg{Type: tea.KeySpace}
	updated, _ = m.Update(space)
	m = updated.(model)

	if !m.worktree {
		t.Fatal("worktree should be true after space")
	}

	updated, _ = m.Update(space)
	m = updated.(model)

	if m.worktree {
		t.Fatal("worktree should be false after second space")
	}
}

func TestSettingsPageTogglesOpenMode(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModel(repos, false, localRepos, false)

	ctrlS := tea.KeyMsg{Type: tea.KeyCtrlS}
	updated, _ := m.Update(ctrlS)
	m = updated.(model)

	down := tea.KeyMsg{Type: tea.KeyDown}
	updated, _ = m.Update(down)
	m = updated.(model)

	if m.settingsIndex != 1 {
		t.Fatalf("settingsIndex should be 1, got %d", m.settingsIndex)
	}

	space := tea.KeyMsg{Type: tea.KeySpace}
	updated, _ = m.Update(space)
	m = updated.(model)

	if !m.openMode {
		t.Fatal("openMode should be true after space")
	}

	if !m.localOnly {
		t.Fatal("localOnly should be true when openMode is true")
	}

	updated, _ = m.Update(space)
	m = updated.(model)

	if m.openMode {
		t.Fatal("openMode should be false after second space")
	}
}

func TestSettingsPageNavigation(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModel(repos, false, localRepos, false)

	ctrlS := tea.KeyMsg{Type: tea.KeyCtrlS}
	updated, _ := m.Update(ctrlS)
	m = updated.(model)

	if m.settingsIndex != 0 {
		t.Fatalf("settingsIndex should start at 0, got %d", m.settingsIndex)
	}

	down := tea.KeyMsg{Type: tea.KeyDown}
	updated, _ = m.Update(down)
	m = updated.(model)

	if m.settingsIndex != 1 {
		t.Fatalf("settingsIndex should be 1 after down, got %d", m.settingsIndex)
	}

	updated, _ = m.Update(down)
	m = updated.(model)

	if m.settingsIndex != 0 {
		t.Fatalf("settingsIndex should wrap to 0, got %d", m.settingsIndex)
	}

	up := tea.KeyMsg{Type: tea.KeyUp}
	updated, _ = m.Update(up)
	m = updated.(model)

	if m.settingsIndex != 1 {
		t.Fatalf("settingsIndex should wrap to 1 after up, got %d", m.settingsIndex)
	}
}

func TestOpenOnlyModelDisablesLocalToggleAndSettings(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModelWithControls(repos, false, localRepos, true, false, false)

	tab := tea.KeyMsg{Type: tea.KeyTab}
	updated, _ := m.Update(tab)
	m = updated.(model)
	if m.localOnly {
		t.Fatal("localOnly should remain false when local toggle is disabled")
	}

	ctrlS := tea.KeyMsg{Type: tea.KeyCtrlS}
	updated, _ = m.Update(ctrlS)
	m = updated.(model)
	if m.currentPage != pageMain {
		t.Fatal("currentPage should remain main when settings are disabled")
	}
}

func TestOpenOnlyViewHidesLocalToggleAndSettingsHints(t *testing.T) {
	repos := []github.Repo{
		{Name: "foo", FullName: "org/foo"},
	}
	localRepos := map[string]bool{"org/foo": true}

	m := newModelWithControls(repos, false, localRepos, true, false, false)
	view := m.View()

	if strings.Contains(view, "tab: toggle local") {
		t.Fatal("view should not show local toggle hint for open-only mode")
	}
	if strings.Contains(view, "ctrl+s: settings") {
		t.Fatal("view should not show settings hint for open-only mode")
	}
}

func TestNormalizeBranchesForFeaturePrompt(t *testing.T) {
	got := normalizeBranchesForFeaturePrompt(
		[]string{"origin/main", "develop", "origin/develop", "release", "main"},
		"main",
	)
	want := []string{"main", "develop", "release"}

	if len(got) != len(want) {
		t.Fatalf("len(got)=%d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestParseWorktreeInlineInput(t *testing.T) {
	name, base := parseWorktreeInlineInput("feature/login:develop")
	if name != "feature/login" {
		t.Fatalf("name=%q, want %q", name, "feature/login")
	}
	if base != "develop" {
		t.Fatalf("base=%q, want %q", base, "develop")
	}

	name, base = parseWorktreeInlineInput("feature/one")
	if name != "feature/one" || base != "" {
		t.Fatalf("got (%q,%q), want (%q,%q)", name, base, "feature/one", "")
	}
}

func TestWorktreeOptionsForRepoHidesRepoRoot(t *testing.T) {
	repo := github.Repo{FullName: "org/foo"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)
	m.repoWorktrees[repo.FullName] = []string{"main", "review"}

	options := m.worktreeOptionsForRepo(&repo)
	if len(options) != 3 {
		t.Fatalf("len(options)=%d, want 3", len(options))
	}
	if options[0] != "main" || options[1] != "review" {
		t.Fatalf("unexpected options prefix: %v", options[:2])
	}
	if options[2] != "+ Create new worktree" {
		t.Fatalf("last option=%q, want %q", options[2], "+ Create new worktree")
	}
}

func TestEnsureSelectedRepoWorktreesLoadedLoadsOnceAndNormalizes(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)

	loadCalls := 0
	m.worktreeLoader = func(repo github.Repo) ([]string, error) {
		loadCalls++
		return []string{" main ", "", "review", "main"}, nil
	}

	m.ensureSelectedRepoWorktreesLoaded()

	if loadCalls != 1 {
		t.Fatalf("loadCalls=%d, want 1", loadCalls)
	}
	got := m.repoWorktrees[repo.FullName]
	if len(got) != 2 {
		t.Fatalf("len(worktrees)=%d, want 2", len(got))
	}
	if got[0] != "main" || got[1] != "review" {
		t.Fatalf("worktrees=%v, want [main review]", got)
	}

	m.ensureSelectedRepoWorktreesLoaded()
	if loadCalls != 1 {
		t.Fatalf("loadCalls after second ensure=%d, want 1", loadCalls)
	}
}

func TestEnsureSelectedRepoWorktreesLoadedSkipsNonLocalRepo(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{}, true)

	loadCalls := 0
	m.worktreeLoader = func(repo github.Repo) ([]string, error) {
		loadCalls++
		return []string{"main"}, nil
	}

	m.ensureSelectedRepoWorktreesLoaded()

	if loadCalls != 0 {
		t.Fatalf("loadCalls=%d, want 0", loadCalls)
	}
	if len(m.repoWorktrees[repo.FullName]) != 0 {
		t.Fatalf("expected no cached worktrees for non-local repo")
	}
}

func TestOpenModeViewShowsOpenedWorktreeHighlight(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)
	m.repoWorktrees[repo.FullName] = []string{"main"}
	m.openedWorktrees[repo.FullName] = map[string]bool{"main": true}
	m.focusWorktreePane = true

	view := m.View()

	if !strings.Contains(view, "main") || !strings.Contains(view, "· open") {
		t.Fatalf("view missing open marker, got: %q", view)
	}
}

func TestMainViewShowsScopeAndTabKeybind(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)
	view := m.View()

	if !strings.Contains(view, "1 repo · all") {
		t.Fatalf("view missing count and scope in header, got: %q", view)
	}
	if !strings.Contains(view, "tab scope") {
		t.Fatalf("view missing tab keybind, got: %q", view)
	}
}

func TestRepoListReflectsOpenedReposAfterRefresh(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo"}
	m := newModelWithControls([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true, true, false)
	m.openedRepos = map[string]bool{"org/foo": true}
	m.repoList.SetItems(m.filterRepos(""))

	items := m.repoList.Items()
	if len(items) != 1 {
		t.Fatalf("len(items)=%d, want 1", len(items))
	}
	ri := items[0]
	if !ri.IsOpen {
		t.Fatal("expected repo to be marked open after refresh")
	}
}

func TestNewFeaturePromptModelDefaultBranchSelected(t *testing.T) {
	m := newFeaturePromptModel([]string{"develop", "main"}, "main", true)
	if len(m.baseBranches) == 0 {
		t.Fatal("expected base branches")
	}
	if m.baseBranches[m.baseIndex] != "main" {
		t.Fatalf("selected base branch=%q, want %q", m.baseBranches[m.baseIndex], "main")
	}
}

func TestNewFeaturePromptModelWithoutCreateStepStartsAtBaseSelection(t *testing.T) {
	m := newFeaturePromptModel([]string{"develop", "main"}, "main", false)
	if m.step != featurePromptStepBase {
		t.Fatalf("step=%v, want %v", m.step, featurePromptStepBase)
	}
	if !m.createFeature {
		t.Fatal("createFeature should be true when create step is skipped")
	}
	if m.selectedBase != "main" {
		t.Fatalf("selectedBase=%q, want %q", m.selectedBase, "main")
	}
}

func TestNewCloneWorktreeOptionsModelDefaults(t *testing.T) {
	m := newCloneWorktreeOptionsModel("main", []string{"main"}, true)
	if !m.createDefault {
		t.Fatal("default worktree should start enabled")
	}
	if !m.createReview {
		t.Fatal("review worktree should start enabled")
	}
	if len(m.customWorktree) != 0 {
		t.Fatal("custom worktrees should start empty")
	}
}

func TestFeaturePromptVisibleRangeCentersSelectionWhenPossible(t *testing.T) {
	start, end := featurePromptVisibleRange(20, 10, 6)
	if start != 7 {
		t.Fatalf("start=%d, want 7", start)
	}
	if end != 13 {
		t.Fatalf("end=%d, want 13", end)
	}
}

func TestFeaturePromptVisibleRangeClampsNearEdges(t *testing.T) {
	start, end := featurePromptVisibleRange(20, 0, 6)
	if start != 0 || end != 6 {
		t.Fatalf("near start range=(%d,%d), want (0,6)", start, end)
	}

	start, end = featurePromptVisibleRange(20, 19, 6)
	if start != 14 || end != 20 {
		t.Fatalf("near end range=(%d,%d), want (14,20)", start, end)
	}
}

func TestDefaultWorktreeIndexPrefersDefaultBranch(t *testing.T) {
	options := []string{"feat-x", "main", "review"}
	if got := defaultWorktreeIndex(options, "main"); got != 1 {
		t.Fatalf("defaultWorktreeIndex=%d, want 1", got)
	}
	if got := defaultWorktreeIndex(options, "feat-x"); got != 0 {
		t.Fatalf("defaultWorktreeIndex=%d, want 0 for explicit default", got)
	}
}

func TestDefaultWorktreeIndexFallsBackToMainThenMaster(t *testing.T) {
	options := []string{"develop", "master", "feat-x"}
	if got := defaultWorktreeIndex(options, "trunk"); got != 1 {
		t.Fatalf("defaultWorktreeIndex=%d, want 1 (master fallback)", got)
	}
	if got := defaultWorktreeIndex(options, ""); got != 1 {
		t.Fatalf("defaultWorktreeIndex=%d, want 1 with empty default", got)
	}
	if got := defaultWorktreeIndex([]string{"a", "b"}, "trunk"); got != 0 {
		t.Fatalf("defaultWorktreeIndex=%d, want 0 when no branch matches", got)
	}
}

func TestWorktreeCursorSeedsToDefaultBranch(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo", DefaultBranch: "main"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)
	m.repoWorktrees[repo.FullName] = []string{"feat-x", "main", "review"}

	options := m.worktreeOptionsForRepo(&repo)
	if got := m.worktreeCursor(&repo, options); got != 1 {
		t.Fatalf("worktreeCursor=%d, want 1 (main)", got)
	}
	// Seeded value must persist across calls.
	if got := m.worktreeCursor(&repo, options); got != 1 {
		t.Fatalf("worktreeCursor after seed=%d, want 1", got)
	}
}

func TestWorktreeCursorKeepsExplicitSelection(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo", DefaultBranch: "main"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)
	m.repoWorktrees[repo.FullName] = []string{"main", "feat-x"}
	m.worktreeSelection[repo.FullName] = 1

	options := m.worktreeOptionsForRepo(&repo)
	if got := m.worktreeCursor(&repo, options); got != 1 {
		t.Fatalf("worktreeCursor=%d, want 1 (explicit)", got)
	}
}

func TestWorktreeCursorClampsStaleIndex(t *testing.T) {
	repo := github.Repo{Name: "foo", FullName: "org/foo", DefaultBranch: "main"}
	m := newModel([]github.Repo{repo}, false, map[string]bool{"org/foo": true}, true)
	m.repoWorktrees[repo.FullName] = []string{"main", "feat-x"}
	m.worktreeSelection[repo.FullName] = 9

	options := m.worktreeOptionsForRepo(&repo)
	if got := m.worktreeCursor(&repo, options); got != 0 {
		t.Fatalf("worktreeCursor=%d, want 0 (main after clamp)", got)
	}
}

func TestPickerLoadsWorktreesOnlyOnRight(t *testing.T) {
	repos := []github.Repo{{FullName: "org/one", Name: "one", Description: "First description"}, {FullName: "org/two", Name: "two", Description: "Second description"}}
	m := newModel(repos, false, map[string]bool{"org/one": true, "org/two": true}, true)
	calls := 0
	m.worktreeLoader = func(repo github.Repo) ([]string, error) { calls++; return []string{"feature"}, nil }
	send := func(msg tea.Msg) { next, _ := m.Update(msg); m = next.(model) }
	send(tea.WindowSizeMsg{Width: 46, Height: 12})
	send(tea.KeyMsg{Type: tea.KeyDown})
	if view := m.View(); strings.Contains(view, "Worktrees") || strings.Contains(view, "First description") || !strings.Contains(view, "Second description") {
		t.Fatal(view)
	}
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("two")})
	if calls != 0 {
		t.Fatal("loaded worktrees during search")
	}
	send(tea.KeyMsg{Type: tea.KeyRight})
	if view := m.View(); calls != 1 || !strings.Contains(view, "feature") || !strings.Contains(view, "org/two") {
		t.Fatal(view)
	}
	send(tea.KeyMsg{Type: tea.KeyLeft})
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.selected == nil || m.selected.FullName != "org/two" || m.selectedWorktree != "" {
		t.Fatal("expected primary checkout")
	}
}

func TestPickerStatusKeepsSelectionAndRanksEmptyQuery(t *testing.T) {
	repos := []github.Repo{{FullName: "a/remote"}, {FullName: "a/local"}, {FullName: "a/recent"}, {FullName: "a/open"}}
	m := newModel(repos, false, nil, true)
	m.recent = map[string]int{"a/recent": 1}
	m.repoList.CursorDown()
	for _, msg := range []tea.Msg{OpenSessions{Repos: map[string]bool{"a/open": true}}, LocalRepos{Repos: map[string]bool{"a/local": true, "a/recent": true}}} {
		next, _ := m.Update(msg)
		m = next.(model)
		if m.repoList.cursor != 1 || m.selectedRepoFromList().FullName != "a/local" {
			t.Fatal("discovery moved selection")
		}
	}
	items := m.filterRepos("")
	for i, want := range []string{"a/open", "a/recent", "a/local", "a/remote"} {
		if items[i].FullName != want {
			t.Fatalf("rank %d: got %s, want %s", i, items[i].FullName, want)
		}
	}
}
