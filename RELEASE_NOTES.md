# Release Notes

## 0.0.23 - 2026-12-30

Automatic preservation of local changes during legacy migration:
- The picker, `ezgit open`, and `ezgit wt add` now migrate eligible legacy checkouts without stashing or committing staged, unstaged, untracked, or ignored files.
- A dirty default checkout moves to a matching dated branch and worktree such as `main-2026-12-30` or `master-2026-12-30`, leaving a clean primary checkout at the same commit.
- Other dirty checkouts keep their branch or detached HEAD in `dirty-YYYY-MM-DD` worktrees.
  Generated names use numeric suffixes to avoid collisions.
- The first open resumes preserved work unless you select a specific worktree.
  Subsequent opens use the primary checkout by default.

Stop processes using legacy checkouts before migration because their paths change.

## 0.0.22 - 2026-12-30

Faster repository picker:
- Search cached repositories while EzGit checks local directories and tmux sessions in the background.
  Expired personal and configured organization caches remain searchable during refresh.
- Scan one row per repository, with the description shown only for the highlighted result.
- With an empty search, open sessions and recently opened local repositories appear near the top.
- Press `right` to view or create worktrees and `left` to return to search.

## 0.0.21 - 2026-12-30

Legacy worktree migration:
- `ezgit open` and `ezgit wt add` automatically migrate eligible EzGit bare-layout repositories on first use.
- The default-branch checkout becomes the primary checkout, and other worktrees move to the configured `.worktrees` directory without recloning or losing Git history, remotes, or stashes.
- Migration refuses dirty or locked checkouts, ambiguous defaults, and destination collisions.
  Normal clones, standalone bare repositories, and read-only commands are unaffected.

## 0.0.20 - 2026-11-27

Repository and worktree layout:
- Primary clones use `~/git/<host>/<owner>/<repo>` by default and accept host-qualified names and Git URLs in addition to GitHub shorthand.
- `ezgit wt add` creates a separate linked checkout under `~/git/.worktrees/<host>/<owner>/<repo>/<name>` without converting the primary clone.
  Use `--base` to choose a starting ref or commit and `--json` to return the checkout path, branch, and base commit.
- `ezgit wt prune` previews inactive worktrees; `--apply` removes eligible clean checkouts without deleting branches.
- The picker can create and open a linked worktree explicitly.
  `ezgit open` only opens existing checkouts.

Data-loss fixes:
- `ezgit convert` no longer discards work: it refuses to run while uncommitted, untracked, or ignored files or linked worktrees exist, and refuses repositories already in worktree layout, which previously lost every worktree.
- Conversion now keeps the existing `.git` directory, so `origin`, remote branches, stashes, local config, and hooks survive. Previously `origin` was repointed at the repository's own path and remote branches were dropped.
- `-w` branches are validated before the repository changes.

Non-interactive behavior:
- Stdin from `/dev/null` is no longer treated as a terminal, and end of input now cancels the existing-clone prompt. Previously this looped forever, writing output without limit.

Security:
- A `config.toml` in the working directory is no longer loaded automatically, because a checkout could use it to run commands through `open_command`. Use `--config ./config.toml` for a file you trust.
- Repository and organization arguments that could resolve outside `clone_dir` or the cache directory, such as `../repo`, are rejected.

SSH:
- `~/.ssh/id_rsa` is no longer required. Clones use your normal ssh setup unless `--key-path` is passed, and existing repositories no longer need a valid key.

Upgrade notes:
- Existing clones and worktrees are not moved or converted.
  Set `[git].root` to change the default `~/git` root; `[git].clone_dir` remains supported for legacy GitHub clones.
- Move any `./config.toml` you rely on to `~/.config/ezgit/config.toml`, or pass `--config`.
- Repositories converted by earlier versions may still have `origin` pointing at their own path. Check with `git -C <repo>/.git remote get-url origin` and fix with `git remote set-url origin <url>`, then add the refspec with `git config remote.origin.fetch "+refs/heads/*:refs/remotes/origin/*"` and run `git fetch origin`.

## 0.0.19 - 2026-09-07

TUI cache refresh:
- Added `ctrl+r` to refresh configured organization and personal repository caches from the unified TUI, then reopen the picker with updated results.
- Waited for any startup background refresh before starting the requested refresh.
- Added the refresh shortcut to the TUI footer and regression tests for shortcut handling.

Maintenance:
- Aligned landing and Nix validation workflows and removed the embedded land skill.

## 0.0.18 - 2026-08-31

Constrained-width TUI rendering:
- Truncated repository names, descriptions, tmux session names, mode tabs, and footer instructions to the terminal's reported display width so the unified TUI remains stable inside narrow herdr modals.
- Accounted for wide Unicode characters when truncating and clamped component widths for very narrow terminals.
- Added regression coverage that verifies every rendered line fits within a constrained modal width.

## 0.0.17 - 2026-08-19

Default-branch worktree selection:
- Opening a repo without a worktree now opens the default-branch worktree (`main`/`master`, falling back to the first worktree) for repos using the worktree layout; regular clones still open the repo root.
- The TUI worktree pane preselects the default-branch worktree.
- Removed the forced standalone worktree-selection prompt on `ezgit open <repo>` now that the default resolves automatically.
- Explicit worktree selection (CLI argument or TUI worktree pane) still takes precedence.

## 0.0.16 - 2026-08-19

TUI picker redesign:
- Replaced the paged repo list with fzf-style scrolling so the cursor moves smoothly without page swaps.
- Kept every layout region at a fixed height; typing a filter no longer shifts the UI, including zero-match states.
- Decluttered the picker: borderless search prompt, live repo count and scope in the header, single-line footer, and right-aligned `local`/`open` markers instead of badge chips.
- Tightened the open-mode worktree pane: single-spaced windowed rows, `+ new worktree` inline create, and pane heights pinned so borders never move.

## 0.0.15 - 2026-08-13

CLI behavior fixes:
- Kept `ezgit clone --bare` non-interactive by applying the default CLI worktree plan without opening the worktree-selection TUI.
- Removed the unreachable `connect` command while retaining tmux session support for the root TUI.

## 0.0.14 - 2026-07-05

Agent-friendly CLI follow-ups:
- Added `ezgit list worktrees <repo>` and `ezgit describe <repo>` for local repo metadata.
- Added root `ezgit --version` / `ezgit -v` output.
- Kept the TUI picker limited to bare `ezgit`; subcommands now require CLI arguments.
- Made `ezgit open <repo>` open the repo root while `ezgit open <repo> <worktree>` ensures/converts to worktree layout.

## 0.0.13 - 2026-07-05

Agent-friendly CLI surface:
- Added `ezgit list orgs` for one-line cached organization output.
- Added `ezgit list repos` and `ezgit list repos --local` for scriptable repo discovery.
- Registered explicit `clone`, `add`, and `open` commands in help, with `ezgit clone --worktree` / `--bare` for bare metadata plus worktrees.
- Made cached organization listing deterministic.

## 0.0.12 - 2026-02-27

Warm-path performance and open-flow improvements:
- Reduced interactive open latency by removing redundant worktree checks and switching open-command shell execution from `bash -lc` to `bash -c`.
- Added in-memory `GetAllRepos` snapshot caching with file-signature validation and TTL-aware expiry, dramatically reducing repeated cache deserialization and allocations.
- Wired lazy worktree loading into `ezgit open` picker so worktrees resolve on demand for selected local repos.
- Pre-seeded default-branch lookup from already loaded repositories in fuzzy/open/root flows to avoid extra cache scans.
- Added regression coverage for cache snapshot invalidation/expiry, open worktree loader behavior, and default-branch lookup seeding.

## 0.0.11 - 2026-02-27

Startup performance and responsiveness improvements:
- Reduced no-arg startup latency by loading cached repositories immediately and running stale cache refresh in the background for picker-based flows.
- Added lazy worktree loading in the open picker so worktrees are resolved on demand for selected local repositories instead of eagerly scanning all local repos.
- Parallelized and streamlined startup prep (local repo detection, tmux/opened-state mapping, cache-refresh targets) and removed redundant default-branch/cache lookups.
- Added startup benchmark coverage and helper scripts to measure key hot paths (`fuzzy` prep, worktree discovery, cache deserialization, local repo detection), plus expanded regression tests for cache/default-branch/worktree-loading behavior.

## 0.0.10 - 2026-02-26

Picker and worktree UX refinements:
- Improved the no-arg `ezgit` picker with a richer split-pane layout and inline worktree creation from the right pane.
- Added `all/local/opened` scope cycling with clearer status badges (`[local]`, `[open]`) and tmux session matching improvements for open detection.
- Updated worktree list behavior to hide repo root, highlight opened worktrees, and keep keybind guidance in a bottom status box.
- Added regression tests for picker state, tmux session matching, and worktree inline parsing.

## 0.0.9 - 2026-02-26

Release version injection fix:
- Updated version resolution so link-time injected values (`-ldflags -X .../internal/version.Value=<version>`) take precedence over embedded `internal/version/VERSION`.
- Added regression tests for injected-vs-embedded version selection.

## 0.0.8 - 2026-02-26

Packaging/version output fix:
- Updated Nix flake build settings to inject a release version at link time for non-local flake builds, preventing release-tag builds from reporting `0.0.0-dev` in `ezgit version`.

## 0.0.7 - 2026-02-26

Unified command interface and worktree UX improvements:
- Collapsed primary flows into `ezgit [owner/repo] [worktree]` with `--no-open`, removing separate clone/open/add/connect/tui command surface from help.
- Removed config-driven default worktree mode so regular clones remain possible unless worktree intent is explicit.
- Added dynamic worktree planning UI for clone/convert to add or remove multiple custom worktrees inline.
- Updated docs and config examples for `open_command`, including fixed `sesh` usage with absolute path and a tmux session example using `org/repo[/worktree]` names.

## 0.0.6 - 2026-02-26

Clone/worktree reliability and cache behavior fixes:
- Fixed clone behavior when destination already exists, including interactive open-or-convert handling for existing non-worktree repos in worktree mode.
- Added zoxide path registration for repo roots and worktrees created by clone/add/convert flows.
- Fixed custom worktree branch selection UI to support long branch lists with visible scrolling/windowing.
- Fixed cache TTL handling so incremental refresh skips remote fetches while cache is still fresh.
- Updated README command and behavior docs to match current functionality.

## 0.0.5 - 2026-02-17

Worktree command flow improvements:
- Added `ezgit add <repo> <worktreename>` for creating a worktree in an existing clone.
- Updated `ezgit clone <repo> <worktreename>` to run non-interactively: it creates default worktrees plus the specified worktree, or just adds the worktree when already cloned.
- Updated `ezgit open <repo> <worktree-name>` to clone/add as needed and then attach via `sesh connect`.

## 0.0.3 - 2026-02-11

Versioning and release safety improvements:
- Added a PR version guard workflow that enforces version bumps for code changes.
- Added a release tag/version consistency check to prevent mismatched releases.
- Added a local pre-push hook option to catch missing version bumps before push.

## 0.0.1 - 2026-02-09

Initial release of `ezgit`.

Highlights:
- Repository clone, open, convert, cache, connect, and tui command flows.
- Worktree-first workflows for clone/open/convert.
- Configurable open command with path/repo placeholders.
- Incremental cache refresh behavior.
- Nix flake support for build and run.
