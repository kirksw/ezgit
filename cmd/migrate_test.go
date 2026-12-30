package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kirksw/ezgit/internal/config"
)

func makeLegacyCheckouts(t *testing.T) (*config.Config, string) {
	t.Helper()
	cfg, path := newSafetyEnv(t)
	cloneSafetyRepo(t, cfg, path)
	writeMigrationFile(t, filepath.Join(path, "README.md"), "stash me\n")
	runSafetyGit(t, path, "stash", "push", "-m", "keep me")
	runSafetyGit(t, path, "config", "ezgit.test", "keep me")
	writeMigrationFile(t, filepath.Join(path, ".git", "hooks", "test-hook"), "keep me\n")
	convertSafetyRepo(t, path)
	return cfg, path
}

func writeMigrationFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func convertSafetyRepo(t *testing.T, path string) {
	t.Helper()
	setConvertFlags(t, []string{"main", "develop"}, false)
	if err := runConvert(nil, []string{path}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenMigratesLegacyLayoutAndPreservesGitState(t *testing.T) {
	cfg, legacy := makeLegacyCheckouts(t)
	cfg.Git.Root = filepath.Join(t.TempDir(), "git")
	repo, _ := parseRepository("acme/repo")
	primary := filepath.Join(cfg.GetGitRoot(), "github.com", "acme", "repo")
	develop := repo.worktreePath(cfg, "develop")
	metadata := filepath.Join(legacy, ".git")
	origin := runSafetyGit(t, metadata, "remote", "get-url", "origin")
	refs := runSafetyGit(t, metadata, "show-ref")
	stash := runSafetyGit(t, filepath.Join(legacy, "main"), "stash", "list")
	// The legacy primary checkout had a separate HEAD reflog.
	legacyReflog := runSafetyGit(t, filepath.Join(legacy, "main"), "reflog", "show", "--format=%s", "HEAD")
	capture := filepath.Join(t.TempDir(), "opened")
	t.Setenv("EZGIT_TEST_OPENED", capture)
	cfg.Git.OpenCommand = `printf '%s\n%s\n' "$absPath" "$worktree" > "$EZGIT_TEST_OPENED"`

	if ctx, err := buildOpenCommandContext(cfg, "acme/repo", "develop"); err != nil || filepath.Base(ctx.AbsPath) != "develop" {
		t.Fatalf("read-only context: %+v, %v", ctx, err)
	}
	if _, err := os.Stat(metadata); err != nil {
		t.Fatalf("read-only lookup changed the legacy layout: %v", err)
	}
	if err := runOpenCommand(cfg, "acme/repo", "develop"); err != nil {
		t.Fatal(err)
	}
	readOpened := func(path, worktree string) {
		t.Helper()
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(capture)
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.Split(string(data), "\n")
		opened, err := filepath.EvalSymlinks(parts[0])
		if err != nil || opened != real || len(parts) != 3 || parts[1] != worktree {
			t.Fatalf("opened %q, want %s and worktree %q", data, path, worktree)
		}
	}
	readOpened(develop, "develop")
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy container remains: %v", err)
	}
	for _, tc := range []struct{ path, branch string }{{primary, "main"}, {develop, "develop"}} {
		if got := runSafetyGit(t, tc.path, "symbolic-ref", "--short", "HEAD"); got != tc.branch {
			t.Fatalf("%s branch = %q", tc.path, got)
		}
		if got := runSafetyGit(t, tc.path, "status", "--porcelain"); got != "" {
			t.Fatalf("%s status = %q", tc.path, got)
		}
	}
	if got := runSafetyGit(t, primary, "rev-parse", "--is-bare-repository"); got != "false" {
		t.Fatalf("primary bare = %q", got)
	}
	for _, tc := range []struct {
		want string
		args []string
	}{
		{origin, []string{"remote", "get-url", "origin"}},
		{refs, []string{"show-ref"}},
		{stash, []string{"stash", "list"}},
		{"keep me", []string{"config", "ezgit.test"}},
	} {
		if got := runSafetyGit(t, primary, tc.args...); got != tc.want {
			t.Fatalf("git %v = %q; want %q", tc.args, got, tc.want)
		}
	}
	if log := runSafetyGit(t, primary, "reflog", "show", "--format=%s", "HEAD"); legacyReflog == "" || !strings.Contains(log, legacyReflog) {
		t.Fatalf("primary reflog %q does not contain %q", log, legacyReflog)
	}
	if b, err := os.ReadFile(filepath.Join(primary, ".git", "hooks", "test-hook")); err != nil || string(b) != "keep me\n" {
		t.Fatalf("hook = %q, %v", b, err)
	}
	if err := runOpenCommand(cfg, "acme/repo", ""); err != nil {
		t.Fatal(err)
	}
	readOpened(primary, "")
}

func TestWorktreeAddMigratesLegacyLayoutInPlace(t *testing.T) {
	cfg, primary := makeLegacyCheckouts(t)
	repo, _ := parseRepository("acme/repo")
	runSafetyGit(t, filepath.Join(primary, ".git"), "worktree", "add", "--detach", filepath.Join(primary, "review"), "HEAD")
	reviewHead := runSafetyGit(t, filepath.Join(primary, "review"), "rev-parse", "HEAD")
	result, err := createLinkedWorktree(cfg, repo, "new-feature", "refs/heads/develop")
	if err != nil {
		t.Fatal(err)
	}
	if got := runSafetyGit(t, primary, "rev-parse", "--is-bare-repository"); got != "false" {
		t.Fatalf("primary bare = %q", got)
	}
	if got := runSafetyGit(t, result.Path, "symbolic-ref", "--short", "HEAD"); got != "new-feature" {
		t.Fatalf("new feature branch = %q", got)
	}
	if got := runSafetyGit(t, repo.worktreePath(cfg, "review"), "rev-parse", "HEAD"); got != reviewHead {
		t.Fatalf("detached checkout moved from %s to %s", reviewHead, got)
	}
}

func TestLegacyMigrationLeavesBlockedReposUntouched(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		block        func(*testing.T, *config.Config, repository, string)
	}{
		{"dirty", "local changes", func(t *testing.T, _ *config.Config, _ repository, root string) {
			writeMigrationFile(t, filepath.Join(root, "develop", "README.md"), "uncommitted\n")
		}},
		{"ignored", "ignored files", func(t *testing.T, _ *config.Config, _ repository, root string) {
			writeMigrationFile(t, filepath.Join(root, ".git", "info", "exclude"), "scratch\n")
			writeMigrationFile(t, filepath.Join(root, "develop", "scratch"), "keep me\n")
		}},
		{"collision", "already exists", func(t *testing.T, cfg *config.Config, repo repository, _ string) {
			if err := os.MkdirAll(repo.worktreePath(cfg, "develop"), 0755); err != nil {
				t.Fatal(err)
			}
		}},
		{"ambiguous", "both main and master", func(t *testing.T, _ *config.Config, _ repository, root string) {
			runSafetyGit(t, filepath.Join(root, ".git"), "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
			runSafetyGit(t, filepath.Join(root, ".git"), "worktree", "add", "-b", "master", filepath.Join(root, "master"), "HEAD")
		}},
		{"locked", "locked", func(t *testing.T, _ *config.Config, _ repository, root string) {
			runSafetyGit(t, filepath.Join(root, ".git"), "worktree", "lock", filepath.Join(root, "develop"))
		}},
		{"rollback", "cannot verify migrated checkout", func(t *testing.T, cfg *config.Config, repo repository, root string) {
			// Git only loads this bad config once the metadata reaches its new path.
			canonicalRoot, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			cfg.Git.Root = canonicalRoot
			include := filepath.Join(t.TempDir(), "bad-config")
			writeMigrationFile(t, include, "not valid git config\n")
			pattern := filepath.Join(canonicalRoot, repo.Host, repo.Owner, repo.Name, ".git")
			runSafetyGit(t, filepath.Join(root, ".git"), "config", "--add", "includeIf.gitdir:"+pattern+".path", include)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, root := makeLegacyCheckouts(t)
			repo, _ := parseRepository("acme/repo")
			tc.block(t, cfg, repo, root)
			metadata := filepath.Join(root, ".git")
			before := runSafetyGit(t, metadata, "worktree", "list", "--porcelain")
			err := runOpenCommand(cfg, "acme/repo", "")
			if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("migration error = %v; want %q", err, tc.reason)
			}
			if after := runSafetyGit(t, metadata, "worktree", "list", "--porcelain"); after != before {
				t.Fatalf("legacy layout changed:\nbefore: %s\nafter: %s", before, after)
			}
			if _, err := os.Stat(filepath.Join(root, "main", "README.md")); err != nil {
				t.Fatal(err)
			}
			if tc.name != "collision" {
				if _, err := os.Stat(repo.worktreePath(cfg, "develop")); !os.IsNotExist(err) {
					t.Fatalf("migration destination remains: %v", err)
				}
			}
		})
	}
}

func TestDirtyLegacyOpenRequiresConfirmationAndPreservesCheckout(t *testing.T) {
	cfg, root := makeLegacyCheckouts(t)
	main := filepath.Join(root, "main")
	runSafetyGit(t, main, "switch", "-c", "docs/repo-structure")
	writeMigrationFile(t, filepath.Join(main, "README.md"), "staged\n")
	runSafetyGit(t, main, "add", "README.md")
	writeMigrationFile(t, filepath.Join(main, "README.md"), "unstaged\n")
	writeMigrationFile(t, filepath.Join(main, "untracked"), "keep\n")
	before := runSafetyGit(t, main, "worktree", "list", "--porcelain")
	capture := filepath.Join(t.TempDir(), "opened")
	t.Setenv("EZGIT_TEST_OPENED", capture)
	cfg.Git.OpenCommand = `printf '%s\n%s' "$absPath" "$repoPath" > "$EZGIT_TEST_OPENED"`
	for _, tc := range []struct {
		selected, target string
		accept           bool
	}{{"", "main", false}, {"", "main", true}, {"develop", "develop", true}} {
		asked := false
		err := runOpenWithConfirmation(cfg, "acme/repo", tc.selected, func(dirty, target string) (bool, error) {
			asked = true
			if dirty != "acme/repo/main" || target != "acme/repo/"+tc.target {
				t.Fatalf("unexpected prompt: %s %s", dirty, target)
			}
			return tc.accept, nil
		})
		if !asked {
			t.Fatalf("no confirmation: %v", err)
		}
		data, readErr := os.ReadFile(capture)
		if !tc.accept {
			if err == nil || !os.IsNotExist(readErr) {
				t.Fatalf("cancel: %v, opened: %q", err, data)
			}
			continue
		}
		real, errPath := filepath.EvalSymlinks(filepath.Join(root, tc.target))
		if errPath != nil {
			t.Fatal(errPath)
		}
		want := real + "\nacme/repo/" + tc.target
		if err != nil || readErr != nil || string(data) != want {
			t.Fatalf("opened %q, want %q: %v %v", data, want, err, readErr)
		}
	}
	if got := runSafetyGit(t, main, "worktree", "list", "--porcelain"); got != before {
		t.Fatalf("worktrees changed: %s", got)
	}
	if got := runSafetyGit(t, main, "show", ":README.md"); got != "staged" {
		t.Fatalf("index changed: %s", got)
	}
	for name, want := range map[string]string{"README.md": "unstaged\n", "untracked": "keep\n"} {
		if data, err := os.ReadFile(filepath.Join(main, name)); err != nil || string(data) != want {
			t.Fatalf("%s: %q %v", name, data, err)
		}
	}
}
