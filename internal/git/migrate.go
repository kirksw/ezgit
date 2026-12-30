package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// LegacyMigration maps old checkout names to their new locations.
type LegacyMigration struct {
	Primary    string
	FirstDirty string
	Paths      map[string]string
}

type legacyCheckout struct {
	Worktree
	admin  string
	name   string
	status string
}

// MigrateLegacyLayout moves existing checkouts intact and promotes or builds
// the clean default checkout. A standalone bare repository is not migrated.
func MigrateLegacyLayout(source, primary, linkedRoot string, pendingNames ...string) (result *LegacyMigration, retErr error) {
	source, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	metadata := filepath.Join(source, ".git")
	if info, err := os.Lstat(metadata); os.IsNotExist(err) || (err == nil && !info.IsDir()) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if info, err := os.Lstat(source); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("legacy repository is not a real directory: %s", source)
	}
	source = normalizePathForCompare(source)
	metadata = filepath.Join(source, ".git")
	primary = migrationPath(primary)
	linkedRoot = migrationPath(linkedRoot)
	if strings.ContainsAny(primary+linkedRoot, "\r\n") {
		return nil, fmt.Errorf("migration destinations cannot contain line breaks")
	}
	stage := filepath.Join(filepath.Dir(source), "."+filepath.Base(source)+".ezgit-migrate")
	if err := os.Mkdir(stage, 0700); err != nil {
		return nil, fmt.Errorf("cannot create migration staging directory %s: %w", stage, err)
	}

	tx := migrationMoves{stage: stage}
	defer func() {
		if retErr != nil {
			if err := tx.rollback(); err != nil {
				retErr = errors.Join(retErr, fmt.Errorf("rollback incomplete; preserve %s for recovery: %w", stage, err))
				return
			}
		}
		if err := os.RemoveAll(stage); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("cannot clean up migration staging directory %s: %w", stage, err))
		}
	}()

	checkouts, defaultIndex, err := inspectLegacyLayout(source, metadata)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]string, len(checkouts))
	reserved := make(map[string]bool)
	for _, name := range pendingNames {
		reserved[strings.ToLower(name)] = true
	}
	for _, checkout := range checkouts {
		reserved[strings.ToLower(checkout.name)] = true
	}
	date := time.Now().Format(time.DateOnly)
	defaultBranch := checkouts[defaultIndex].Branch
	var dirtyDefault *legacyCheckout
	firstDirty := ""
	for i, checkout := range checkouts {
		target := filepath.Join(linkedRoot, checkout.name)
		if checkout.status != "" {
			prefix := "dirty"
			if checkout.Branch == defaultBranch {
				dirtyDefault = &checkouts[i]
				prefix = strings.ReplaceAll(defaultBranch, "/", "-")
				refs, err := gitOutput(metadata, "for-each-ref", "--format=%(refname:strip=2)", "refs/heads/")
				if err != nil {
					return nil, err
				}
				for _, ref := range strings.Fields(refs) {
					name, _, _ := strings.Cut(ref, "/")
					reserved[strings.ToLower(name)] = true
				}
			}
			name, err := availableDirtyName(linkedRoot, prefix+"-"+date, reserved)
			if err != nil {
				return nil, err
			}
			reserved[strings.ToLower(name)] = true
			target = filepath.Join(linkedRoot, name)
			if firstDirty == "" || checkout.name == defaultBranch {
				firstDirty = target
			}
		} else if i == defaultIndex {
			target = primary
		}
		if target != source || i != defaultIndex {
			if target == source || pathWithin(source, target) || pathWithin(stage, target) || (i != defaultIndex && pathWithin(primary, target)) {
				return nil, fmt.Errorf("migration destination overlaps the repository: %s", target)
			}
			if err := requireAbsent(target); err != nil {
				return nil, err
			}
		}
		paths[checkout.name] = target
	}

	promoted := &checkouts[defaultIndex]
	if promoted.name == "" {
		if err := tx.buildCleanPrimary(metadata, promoted); err != nil {
			return nil, err
		}
	}
	if err := tx.preparePrimary(metadata, promoted.admin); err != nil {
		return nil, err
	}
	if dirtyDefault != nil {
		firstDirty = paths[dirtyDefault.name]
		if err := tx.preserveDefault(metadata, *dirtyDefault, filepath.Base(firstDirty)); err != nil {
			return nil, err
		}
	}
	original := filepath.Join(stage, "original")
	if err := tx.move(source, original); err != nil {
		return nil, err
	}
	for _, checkout := range checkouts {
		target := paths[checkout.name]
		if err := tx.mkdirParents(filepath.Dir(target)); err != nil {
			return nil, err
		}
		from := filepath.Join(original, checkout.name)
		if checkout.name == "" {
			from = checkout.Path
		}
		if err := tx.move(from, target); err != nil {
			return nil, err
		}
	}
	newMetadata := filepath.Join(primary, ".git")
	if promoted.name != "" {
		if err := tx.move(newMetadata, filepath.Join(stage, "primary-gitfile")); err != nil {
			return nil, err
		}
	}
	if err := tx.move(filepath.Join(original, ".git"), newMetadata); err != nil {
		return nil, err
	}
	adminRoot := filepath.Join(newMetadata, "worktrees")
	promotedAdmin := promoted.admin
	if promoted.name != "" {
		promotedAdmin = filepath.Join(adminRoot, filepath.Base(promoted.admin))
	}
	for _, name := range []string{"HEAD", "index", "ORIG_HEAD"} {
		from := filepath.Join(promotedAdmin, name)
		if name == "ORIG_HEAD" {
			if _, err := os.Lstat(from); os.IsNotExist(err) {
				continue
			}
		}
		if err := tx.replace(from, filepath.Join(newMetadata, name)); err != nil {
			return nil, err
		}
	}
	if err := tx.replace(filepath.Join(stage, "config"), filepath.Join(newMetadata, "config")); err != nil {
		return nil, err
	}
	if log := filepath.Join(stage, "head-log"); fileExists(log) {
		if err := tx.mkdirParents(filepath.Join(newMetadata, "logs")); err != nil {
			return nil, err
		}
		if err := tx.replace(log, filepath.Join(newMetadata, "logs", "HEAD")); err != nil {
			return nil, err
		}
	}
	if err := tx.move(promotedAdmin, filepath.Join(stage, "primary-admin")); err != nil {
		return nil, err
	}
	for i, checkout := range checkouts {
		if i == defaultIndex {
			continue
		}
		admin := filepath.Join(adminRoot, filepath.Base(checkout.admin))
		gitfile := filepath.Join(paths[checkout.name], ".git")
		if err := tx.replaceText(gitfile, "gitdir: "+admin+"\n"); err != nil {
			return nil, err
		}
		if err := tx.replaceText(filepath.Join(admin, "gitdir"), gitfile+"\n"); err != nil {
			return nil, err
		}
	}
	for _, checkout := range checkouts {
		path := paths[checkout.name]
		status, err := migrationStatus(path)
		if err != nil {
			return nil, fmt.Errorf("cannot verify migrated checkout %s: %w", path, err)
		}
		if status != checkout.status {
			return nil, fmt.Errorf("checkout status changed during migration: %s", path)
		}
	}
	if err := os.Remove(original); err != nil {
		return nil, fmt.Errorf("cannot remove the empty legacy container: %w", err)
	}
	return &LegacyMigration{Primary: primary, Paths: paths, FirstDirty: firstDirty}, nil
}

func inspectLegacyLayout(source, metadata string) ([]legacyCheckout, int, error) {
	block := func(reason string) ([]legacyCheckout, int, error) {
		return nil, -1, fmt.Errorf("cannot migrate legacy repository %s: %s", source, reason)
	}
	for _, key := range []string{"core.worktree", "extensions.worktreeConfig"} {
		if value, _ := gitOutput(metadata, "config", "--get", key); strings.TrimSpace(value) != "" {
			return block("unsupported Git setting " + key)
		}
	}
	if fileExists(filepath.Join(metadata, "objects", "info", "alternates")) {
		return block("repository uses an alternate object store")
	}
	trees, err := New().ListWorktreeDetails(metadata)
	if err != nil {
		return block(err.Error())
	}
	if len(trees) < 2 || !trees[0].Bare || (normalizePathForCompare(trees[0].Path) != source && normalizePathForCompare(trees[0].Path) != metadata) {
		return block("no registered legacy checkouts")
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return block(err.Error())
	}
	if len(entries) != len(trees) {
		return block("repository contains files outside its registered worktrees")
	}
	adminRoot := filepath.Join(metadata, "worktrees")
	if info, err := os.Lstat(adminRoot); err != nil || !info.IsDir() {
		return block("invalid worktree metadata directory")
	}
	checkouts := make([]legacyCheckout, 0, len(trees)-1)
	seen := make(map[string]bool)
	for _, tree := range trees[1:] {
		name := filepath.Base(tree.Path)
		path := filepath.Join(source, name)
		if tree.Bare || tree.Prunable || tree.Locked || normalizePathForCompare(tree.Path) != path || !pathWithin(source, path) || name == ".git" || strings.ContainsAny(path, "\r\n") {
			return block("checkout is locked, missing, or not directly inside the legacy repository: " + tree.Path)
		}
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return block("checkout is not a real directory: " + path)
		}
		gitfile := filepath.Join(path, ".git")
		if info, err := os.Lstat(gitfile); err != nil || !info.Mode().IsRegular() {
			return block("checkout has no Git link file: " + path)
		}
		admin, err := gitOutput(path, "rev-parse", "--absolute-git-dir")
		if err != nil {
			return block(err.Error())
		}
		admin = strings.TrimSuffix(admin, "\n")
		info, err := os.Lstat(admin)
		if err != nil || !info.IsDir() || filepath.Dir(admin) != adminRoot || seen[admin] {
			return block("unexpected worktree metadata path: " + admin)
		}
		common, err := os.ReadFile(filepath.Join(admin, "commondir"))
		if err != nil || strings.TrimSpace(string(common)) != "../.." {
			return block("unsupported worktree metadata link: " + admin)
		}
		if err := checkLegacyCheckout(path, admin); err != nil {
			return nil, -1, fmt.Errorf("cannot migrate legacy repository %s: %w", source, err)
		}
		tree.Path = path
		status, err := migrationStatus(path)
		if err != nil {
			return block(err.Error())
		}
		checkouts = append(checkouts, legacyCheckout{Worktree: tree, admin: admin, name: name, status: status})
		seen[admin] = true
	}
	registered, err := os.ReadDir(adminRoot)
	if err != nil || len(registered) != len(checkouts) {
		return block("unexpected entries in the worktree metadata directory")
	}
	defaultRef := RemoteDefaultRef(metadata)
	if defaultRef == "" {
		for _, checkout := range checkouts {
			if checkout.Branch == "main" || checkout.Branch == "master" {
				if defaultRef != "" {
					return block("both main and master are checked out and origin/HEAD is not set")
				}
				defaultRef = "refs/heads/" + checkout.Branch
			}
		}
		if defaultRef == "" {
			ref, _ := gitOutput(metadata, "symbolic-ref", "--quiet", "HEAD")
			defaultRef = strings.TrimSpace(ref)
		}
	}
	branch := strings.TrimPrefix(strings.TrimPrefix(defaultRef, "refs/remotes/origin/"), "refs/heads/")
	hasDirty := false
	checkedOut := -1
	for i, checkout := range checkouts {
		hasDirty = hasDirty || checkout.status != ""
		if branch != "" && checkout.Branch == branch {
			if checkedOut >= 0 {
				return block("default branch is checked out more than once")
			}
			checkedOut = i
		}
	}
	if checkedOut >= 0 && checkouts[checkedOut].status == "" {
		return checkouts, checkedOut, nil
	}
	if !hasDirty || branch == "" {
		return block("default branch is not checked out")
	}
	if _, err := ResolveCommit(metadata, "refs/heads/"+branch); err != nil {
		return block("no local default branch: " + branch)
	}
	// An empty legacy name identifies a new primary, never an existing directory.
	return append(checkouts, legacyCheckout{Worktree: Worktree{Branch: branch}}), len(checkouts), nil
}

func availableDirtyName(root, base string, reserved map[string]bool) (string, error) {
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		if reserved[strings.ToLower(name)] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, name)); os.IsNotExist(err) {
			return name, nil
		} else if err != nil {
			return "", err
		}
	}
}

// Create the ref only if absent. Retarget the linked HEAD without running
// checkout, so its index and working files stay untouched. Undo in reverse order.
func (tx *migrationMoves) preserveDefault(metadata string, checkout legacyCheckout, name string) error {
	commit, err := ResolveCommit(metadata, "refs/heads/"+checkout.Branch)
	if err != nil {
		return err
	}
	ref := "refs/heads/" + name
	if _, err := gitOutput(metadata, "update-ref", "--no-deref", ref, commit, ""); err != nil {
		return fmt.Errorf("cannot create preservation branch %s: %w", name, err)
	}
	tx.undo = append(tx.undo, func() error {
		_, err := gitOutput(metadata, "update-ref", "--no-deref", "-d", ref, commit)
		return err
	})
	return tx.replaceText(filepath.Join(checkout.admin, "HEAD"), "ref: "+ref+"\n")
}

// Populate only the staging directory and a private index. Never switch an
// existing checkout or change its branch, even when the default is absent.
func (tx *migrationMoves) buildCleanPrimary(metadata string, checkout *legacyCheckout) error {
	checkout.Path = filepath.Join(tx.stage, "clean")
	checkout.admin = filepath.Join(tx.stage, "clean-admin")
	for _, dir := range []string{checkout.Path, checkout.admin} {
		if err := os.Mkdir(dir, 0755); err != nil {
			return err
		}
	}
	ref := "refs/heads/" + checkout.Branch
	if err := os.WriteFile(filepath.Join(checkout.admin, "HEAD"), []byte("ref: "+ref+"\n"), 0644); err != nil {
		return err
	}
	cmd := exec.Command("git", "--git-dir="+metadata, "--work-tree="+checkout.Path, "-c", "core.bare=false", "-c", "core.splitIndex=false", "read-tree", "-m", "-u", ref)
	cmd.Dir = checkout.Path
	cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(checkout.admin, "index"))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("cannot stage clean checkout of %s: %w: %s", ref, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func migrationStatus(path string) (string, error) {
	return gitOutput(path, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=normal", "--ignored=traditional", "--ignore-submodules=none")
}

func checkLegacyCheckout(path, admin string) error {
	index, err := gitOutput(path, "ls-files", "-v", "--stage", "-z")
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(index, "\x00") {
		if entry != "" && (entry[0] == 'S' || (entry[0] >= 'a' && entry[0] <= 'z') || strings.HasPrefix(entry[2:], "160000 ")) {
			return fmt.Errorf("checkout uses submodules or hidden index entries: %s", path)
		}
	}
	for _, name := range []string{"HEAD", "index", "gitdir", "commondir"} {
		if info, err := os.Lstat(filepath.Join(admin, name)); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("invalid checkout metadata %s in %s", name, admin)
		}
	}
	for _, name := range []string{"index.lock", "HEAD.lock", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge", "sequencer", "BISECT_START"} {
		if fileExists(filepath.Join(admin, name)) {
			return fmt.Errorf("checkout has a Git operation in progress: %s", path)
		}
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return !os.IsNotExist(err)
}

// Resolve parent aliases even if the destination does not exist. Keep the
// last component so an occupied destination, including a symlink, is rejected.
func migrationPath(path string) string {
	path, _ = filepath.Abs(path)
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	if real, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(real, filepath.Base(path))
	}
	return filepath.Join(migrationPath(parent), filepath.Base(path))
}

func pathWithin(root, path string) bool {
	return strings.HasPrefix(path, root+string(filepath.Separator))
}

func requireAbsent(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("migration destination already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

type migrationMoves struct {
	stage string
	undo  []func() error
}

func (tx *migrationMoves) rollback() error {
	var failures error
	for i := len(tx.undo) - 1; i >= 0; i-- {
		if err := tx.undo[i](); err != nil {
			failures = errors.Join(failures, err)
		}
	}
	return failures
}

func (tx *migrationMoves) move(from, to string) error {
	if err := requireAbsent(to); err != nil {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	tx.undo = append(tx.undo, func() error {
		if err := requireAbsent(from); err != nil {
			return err
		}
		return os.Rename(to, from)
	})
	return nil
}

func (tx *migrationMoves) mkdirParents(path string) error {
	if dir, err := os.Stat(path); err == nil && dir.IsDir() {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("not an accessible directory: %s", path)
	}
	if err := tx.mkdirParents(filepath.Dir(path)); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0755); err != nil {
		return err
	}
	tx.undo = append(tx.undo, func() error { return os.Remove(path) })
	return nil
}

func (tx *migrationMoves) replace(from, to string) error {
	if fileExists(to) {
		backup := filepath.Join(tx.stage, fmt.Sprintf("backup-%d", len(tx.undo)))
		if err := tx.move(to, backup); err != nil {
			return err
		}
	}
	return tx.move(from, to)
}

func (tx *migrationMoves) replaceText(path, content string) error {
	from := filepath.Join(tx.stage, fmt.Sprintf("link-%d", len(tx.undo)))
	if err := os.WriteFile(from, []byte(content), 0644); err != nil {
		return err
	}
	return tx.replace(from, path)
}

func (tx *migrationMoves) preparePrimary(metadata, admin string) error {
	// Only promote admin files that have an equivalent in a normal checkout.
	entries, err := os.ReadDir(admin)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "HEAD", "index", "gitdir", "commondir":
			continue
		case "ORIG_HEAD":
			if entry.Type().IsRegular() {
				continue
			}
		case "logs", "refs":
			if entry.IsDir() {
				items, err := os.ReadDir(filepath.Join(admin, entry.Name()))
				if err == nil && (len(items) == 0 || (entry.Name() == "logs" && len(items) == 1 && items[0].Name() == "HEAD" && items[0].Type().IsRegular())) {
					continue
				}
			}
		}
		return fmt.Errorf("unsupported primary checkout metadata: %s", filepath.Join(admin, entry.Name()))
	}
	for _, name := range []string{"HEAD", "index", "ORIG_HEAD", "HEAD.lock", "index.lock"} {
		path := filepath.Join(metadata, name)
		if info, err := os.Lstat(path); !os.IsNotExist(err) && (err != nil || !info.Mode().IsRegular() || strings.HasSuffix(name, ".lock")) {
			return fmt.Errorf("unsupported or locked Git metadata: %s", path)
		}
	}
	config := filepath.Join(metadata, "config")
	info, err := os.Lstat(config)
	if err != nil || !info.Mode().IsRegular() || fileExists(filepath.Join(metadata, "config.lock")) {
		return fmt.Errorf("missing, invalid, or locked Git config: %s", config)
	}
	data, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	stagedConfig := filepath.Join(tx.stage, "config")
	if err := os.WriteFile(stagedConfig, data, info.Mode().Perm()); err != nil {
		return err
	}
	if _, err := gitOutput(tx.stage, "config", "--file", stagedConfig, "core.bare", "false"); err != nil {
		return err
	}
	if log, err := readOptionalFile(filepath.Join(admin, "logs", "HEAD")); err != nil {
		return err
	} else if len(log) != 0 {
		old, err := readOptionalFile(filepath.Join(metadata, "logs", "HEAD"))
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tx.stage, "head-log"), append(old, log...), 0644)
	}
	return nil
}

func readOptionalFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	return os.ReadFile(path)
}
