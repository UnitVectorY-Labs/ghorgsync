---
layout: default
title: Usage
nav_order: 3
permalink: /usage
---

# Usage
{: .no_toc }

## Table of Contents
{: .no_toc .text-delta }

- TOC
{:toc}

---

## Configuration File

**ghorgsync** is configured with a `.ghorgsync` YAML file placed in the directory where your repositories live. This is the same directory where you run the command.

### Configuration Options

| Option | Type | Default | Description |
|---|---|---|---|
| `organization` | string | — | GitHub organization name to sync (mutually exclusive with `user`) |
| `user` | string | — | GitHub user account name to sync (mutually exclusive with `organization`) |
| `auth_user` | string | — | GitHub CLI username to authenticate as on github.com |
| `auth_switch_back` | boolean | `false` | Restore the previous CLI account after a switch; requires `auth_user` |
| `include_public` | boolean | `true` | Include public repositories |
| `include_private` | boolean | `true` | Include private and internal repositories |
| `include_archived` | boolean | `false` | Include archived repositories |
| `exclude_repos` | array | `[]` | Regular expressions matched against repository names |

{: .highlight }
Exactly one of `organization` or `user` must be specified. They cannot both be set.

### Multiple GitHub Accounts

Set `auth_user` to the GitHub CLI account that should perform this directory's sync. This is independent of `organization` or `user`, which identifies the owner of the repositories.

After the startup gate and configuration validation, ghorgsync checks `gh auth status --hostname github.com --json hosts`. The requested account must already be logged in and have a successful authentication status. If it is already active, no switch is needed. Otherwise, ghorgsync runs `gh auth switch --hostname github.com --user USER` before reading the CLI token and fetching repositories. Actual switches are printed as `system auth [switched] USER`; an unchanged account is quiet.

By default the selected account stays active. With `auth_switch_back: true`, ghorgsync remembers the previous account and restores it after the run, including normal error exits and `--clone` or `--status` runs, but only if ghorgsync switched accounts. If no previous account can be identified, the run stops before switching. Restoration failures are reported and cause exit code `1`. Restoration cannot be guaranteed if the process is interrupted or forcibly terminated.

This feature requires a GitHub CLI version supporting JSON auth status and account switching. Missing CLI support, a missing or unhealthy requested account, and failed switches stop the run before repository operations. Log in to the desired account manually with `gh auth login --hostname github.com` first; ghorgsync does not perform an interactive login.

When `auth_user` is set, `GH_TOKEN` and `GITHUB_TOKEN` must be unset, since they override CLI credentials. Without `auth_user`, existing token resolution is unchanged. Authentication is scoped to github.com. Switching updates the shared CLI active account, so avoid concurrent runs that select different accounts. Git continues using its configured credential helper or SSH keys; switching the CLI account does not replace independent Git credentials or SSH configuration.

See the GitHub CLI manuals for [auth status](https://cli.github.com/manual/gh_auth_status) and [auth switch](https://cli.github.com/manual/gh_auth_switch).

### Exclude Patterns

Every entry in `exclude_repos` is a Go regular expression. Matching is unanchored: `legacy-repo` also matches `my-legacy-repo`. Use `^legacy-repo$` for an exact name. Patterns are matched against the repository name only (not the full URL or owner-qualified path).

```yaml
exclude_repos:
  - "^legacy-repo$"      # exact match
  - "^sandbox-"          # regex: repos starting with "sandbox-"
  - "-archive$"          # regex: repos ending with "-archive"
```

Invalid regex patterns produce a clear configuration error that identifies the offending pattern.

### Configuration Validation

- Exactly one of `organization` or `user` is required; the command exits with an error if both are set, or neither is set.
- Setting both `include_public` and `include_private` to `false` is invalid.
- Invalid YAML produces a clear error message.

## Command-Line Flags

```
ghorgsync [flags]
```

| Flag | Description |
|---|---|
| `--help` | Print usage information and exit |
| `--version` | Print version/build info and exit (format: `ghorgsync version vX.Y.Z (goX.Y, os/arch)`) |
| `--verbose` | Enable verbose diagnostics output (GitHub API requests/responses and local git commands/results; sensitive auth values are redacted). Repeat the flag (`--verbose --verbose`) to enable trace-level output that additionally includes raw git command output and API response bodies. |
| `--no-color` | Disable color output |
| `--no-progress` | Suppress the live progress bar. Action and finding output is still printed; only the re-drawn `%` progress lines are omitted. Useful for scripting, CI pipelines, and when the tool's output is consumed by another program or redirected to a file. |
| `--workers N` | Maximum repositories processed concurrently. Defaults to four times the number of logical CPUs reported by Go, capped at 32. Overrides `GHORGSYNC_WORKERS`; use `1` for sequential processing. Must be a positive integer. `--clean` always runs sequentially. |
| `--git-idle-timeout DURATION` | Cancel a Git command after this long without stdout/stderr activity. Overrides `GHORGSYNC_GIT_IDLE_TIMEOUT`. Defaults to `2m` without output. Use `0` to disable automatic cancellation. |
| `--clone` | Clone-only mode: only clone missing repositories (see [Clone-Only Mode](#clone-only-mode)) |
| `--status` | Status mode: show only dirty repos and branch drift (see [Status Mode](#status-mode)) |
| `--clean` | After each repository's normal sync work, remove its Git-ignored files and directories (see [Ignored Content Cleanup](#ignored-content-cleanup)). Runs without prompting. |
| `--reset-diverged` | Reset clean local default branches that have diverged from `origin` (both ahead and behind) to match the remote default branch (see [Resetting Diverged Branches](#resetting-diverged-branches)). Runs without prompting. |
| `--delete-archived` | Delete verified local clones excluded because they are archived, without prompting. See [Archived Repositories](#archived-repositories). |
| `--force` | With `--delete-archived`, override local content/history protection. Path and repository identity checks still apply. Accepted with `--clean` for compatibility. |
| `--dry-run` | Preview actions for `--clean`, `--delete-archived`, or `--reset-diverged` without deleting files or modifying branch refs. Requires one of these flags. |

No positional arguments are accepted. `-h` and `--help` print help without loading configuration or contacting GitHub. Invalid flag syntax and unknown flags exit with code `2`.

### Mode Flags

The `--clone` and `--status` flags are mode flags that change the sync behavior. Mode flags are mutually exclusive; if multiple mode flags are provided, the command exits with an error. `--clean` and `--reset-diverged` are available only with the default sync mode, so they cannot be combined with `--clone` or `--status`.

### Repository Concurrency

At startup, after configuration validation and before authentication, ghorgsync prints `workers: N` in light gray (plain text when color is disabled), including at normal verbosity. This is the effective worker limit; fewer workers are started when a phase has fewer repositories. With `--clean`, it reports `workers: 1`.

By default, ghorgsync processes up to four repositories per logical CPU (hardware thread), using `min(4 * runtime.NumCPU(), 32)` at process startup. Set `GHORGSYNC_WORKERS` or pass `--workers N` to tune this for your machine and connection. Precedence is **explicit flag > environment variable > 4 × logical CPU count capped at 32**. An unset or empty environment variable uses the default; an invalid selected value produces a configuration error before authentication or repository operations. The startup dotfile gate still takes precedence.

The limit applies to default sync, `--clone`, and `--status`. Missing repositories finish cloning before the existing-repository phase starts. Within each phase, workers take the next repository as soon as they finish; the actual worker count never exceeds the number of repositories in that phase. Commands within a repository retain their sequential order and existing dirty-tree and default-branch rules. Git may create its own subprocesses or threads, so this setting limits repositories, not total OS threads or network connections.

`--workers 1` processes repositories sequentially. Runs with `--clean` also use one worker, including `--force` and `--dry-run`, so each repository's cleanup finishes before the next repository begins. The worker count is still validated.

Parallelism can overlap network waits; the best setting also depends on disk speed, bandwidth, repository sizes, and remote performance. Lower the limit if simultaneous clones or updates contend for those resources. `--verbose` reports discovery and scan times, each repository's processing time, and total elapsed time. Per-repository times overlap and should not be summed as wall-clock runtime.

Results appear in completion order when parallelism is enabled. Summary counts are accumulated serially, and progress advances once per completed repository. Complete output messages (including multiline dirty reports and trace blocks) and progress clear/redraw operations share a lock, preventing interleaved messages or conflicting redraws. Verbose and trace diagnostics carry the repository name; messages from different repositories can alternate between complete blocks. Quiet output and color controls remain unchanged.

### Git Output Inactivity

By default, a Git command is cancelled after **two minutes without output**.
No flag is needed to enable this protection. Customize the limit with
`--git-idle-timeout 5m` or `GHORGSYNC_GIT_IDLE_TIMEOUT=5m`, or disable it with
`--git-idle-timeout 0`. Two minutes is a practical default, not a guarantee that
silent work has stalled. Values use Go duration syntax (`90s`, `2m`, `1h`);
negative or invalid values fail before
authentication. An explicit flag overrides the environment, including `0` to
disable the default or an environment setting. The startup dotfile gate still takes precedence.

The limit is per Git command, including local commands, status mode, and archived-clone verification. It starts
when the command is launched and restarts whenever stdout or stderr produces
bytes, including partial lines and carriage-return progress. Network operations
request Git progress output even when captured. There is no maximum total runtime:
a command that continues producing output can run indefinitely. Progress is
captured internally, preserving quiet default output.

**Output activity is a heuristic, not proof of progress.** Git can legitimately
work silently, and repeated messages can keep a stalled operation alive. Choose a
limit appropriate for your workload, or disable automatic cancellation with `0`.

With `--verbose`, active commands report the repository, operation, elapsed time,
and time without output every 30 seconds. Repeating `--verbose` streams raw output
as it arrives, rather than waiting for completion. These diagnostics are available
with automatic cancellation disabled too. Raw trace output is streamed in full; buffered error diagnostics retain only the
last 64 KiB per command. Machine-readable stdout is not truncated.

On inactivity expiry, the command and its contained helpers are terminated and Git
is reaped. Linux and macOS use a dedicated process group; Windows uses a Job Object,
with Git suspended until it joins the job. These containment mechanisms cover
normal Git descendants; independently launched external services are outside their
scope. Pipe waits after process exit are bounded to two seconds. Ctrl+C cancels
active Git operations through the same mechanism and the command exits unsuccessfully.

A timeout is reported with the repository's existing error category (such as
`fetch-error`), operation, elapsed time, inactivity duration, and configured limit.
Other repositories continue and the summary completes. Operational repository
errors result in exit code `1`. Errors updating submodules
after a successful pull or reset are also reported. No automatic retry, directory removal,
local-change discard, or lock-file deletion is performed. A cancelled clone may
leave a partial directory that needs manual inspection before the next run.

## Runtime Behavior

### Startup Gate

The command only runs when the required dotfile named after the executable, `.ghorgsync`, exists in the current working directory. If the dotfile is missing, the command prints a short message and exits *successfully* (`0`) without performing any API calls, scans, or git operations.

### Sync Workflow

When invoked, **ghorgsync** performs the following steps:

1. **Load configuration** from `.ghorgsync` and validate it.
2. **Resolve authentication** and connect to the GitHub API. See [Installation](INSTALL.md#prerequisites) for configuring authentication.
3. **Fetch the repository list** from the GitHub organization or user account, including default branch metadata.
4. **Filter repositories** by visibility (`include_public`/`include_private`), archived status (`include_archived`), and exclusion patterns.
5. **Scan the local directory**, classify child entries, and report collisions (see [Local Directory Classification](#local-directory-classification)).
6. **Clone missing repositories**, then clean their ignored content if `--clean` was requested.
7. **Process existing repositories** (fetch, audit, conditionally checkout and pull), cleaning ignored content after each repository if `--clean` was requested.
8. **Report remaining findings** (workspaces, unknown folders, excluded-but-present).
9. **Print a summary line** with counts.

During the repository clone/process phase, **ghorgsync** shows a live progress bar on TTY output to indicate completion across managed repositories. The progress bar scales to the full terminal width and uses smooth Unicode block characters (▏▎▍▌▋▊▉█) for high-resolution progress feedback. The layout shows the `repo` label and a padded counter on the left, a proportional bar in the center, and a color-coded percentage on the right:

```
  repo   3/10 [█████████████████▋                                         ]  30%
```

### Clone-Only Mode

When invoked with `--clone`, **ghorgsync** runs a streamlined workflow focused exclusively on cloning missing repositories:

1. **Load configuration** and **resolve authentication** (same as default mode).
2. **Fetch the repository list** and **filter repositories** (same as default mode).
3. **Scan the local directory** to identify which included repositories are missing.
4. **Clone missing repositories** only.
5. **Print a summary line** with counts.

**What is skipped** compared to the default workflow:

- Processing existing repositories (fetch, dirty check, checkout, pull) is entirely skipped.
- Workspaces, unknown folders, and excluded-but-present findings are not reported. Path collisions and unrelated local Git repositories are reported as errors in every mode.
- The progress bar only covers missing repositories to clone.

This mode is useful when you know a new repository has been added to the organization or user account and you want to quickly pull it down without waiting for every existing repository to be fetched and checked.

### Status Mode

When invoked with `--status`, **ghorgsync** runs a read-only workflow that reports which repositories are dirty or not on their default branch:

1. **Load configuration** and **resolve authentication** (same as default mode).
2. **Fetch the repository list** and **filter repositories** (same as default mode).
3. **Scan the local directory** to identify which included repositories exist locally.
4. **Check each existing repository** for dirty state and branch drift.
5. **Print only repositories that are dirty or not on their default branch.**
6. **Print a summary line** with counts.

**What is skipped** compared to the default workflow:

- No git operations that modify the repository (no fetch, no checkout, no pull).
- Missing repositories are not cloned.
- Workspaces, unknown folders, and excluded-but-present findings are not reported. Path collisions and unrelated local Git repositories are reported as errors in every mode.
- Repositories that are clean and on their default branch produce no output.

For dirty repositories, the output from `git status --short` is displayed, showing staged and unstaged changes with git's native color coding when color is enabled. For repositories on a non-default branch (but otherwise clean), the current and default branches are shown.

This mode is useful for quickly surveying which repositories need attention without modifying anything.

### Per-Repository Processing

For each included repository that exists locally:

1. **Verify identity, then fetch:** the origin must match the GitHub repository owner and name before any fetch or sync operation. Missing, unreadable, unsupported, or mismatched origins produce `identity-error`; no further processing or cleanup is attempted for that repository.
2. **Submodule initialization:** `git submodule update --init --recursive` is run after every fetch to initialize any uninitialized submodules, preventing them from appearing as untracked files and causing a false dirty state.
3. **Check dirty state:** detects staged changes, unstaged changes, and untracked files.
4. **If dirty:**
   - Do not checkout or pull.
   - Report the dirty state with current branch, default branch, changed files, and line counts.
5. **If clean:**
   - If not on the default branch, checkout the default branch (branch drift correction).
   - Pull with fast-forward-only semantics (`--ff-only`).
   - If fast-forward fails and `--reset-diverged` is enabled, check whether the local default branch has truly diverged from `origin/<default>` (`ahead > 0` and `behind > 0`); if so, reset to `origin/<default>` (or preview the reset with `--dry-run`).
   - Run `git submodule update --init --recursive` again to update submodule pointers to match any new commits brought in by the pull or reset.
   - Report whether the repo was updated, reset, or already current.

### Resetting Diverged Branches

When a remote repository's history is rewritten (for example, by amending or rebasing and force-pushing the default branch), `git pull --ff-only` fails with a `pull-error` because the local default branch and `origin/<default>` have diverged.

Pass `--reset-diverged` to realign clean local default branches with `origin/<default>` without prompting. Use `--reset-diverged --dry-run` first to preview which repositories would be reset while normal sync still runs:

- **Only true divergence is reset:** `--reset-diverged` triggers only after `git pull --ff-only` fails and `git rev-list --left-right --count HEAD...origin/<default>` confirms the branch is both **ahead and behind** (`ahead > 0` and `behind > 0`).
- **Purely ahead local branches are preserved:** If your local default branch is ahead of `origin/<default>` with `behind == 0` (for example, unpushed local commits), it is never reset.
- **Dirty working trees are protected:** Repositories with staged, unstaged, or non-ignored untracked changes are still reported as `dirty` and skipped.
- **Identity checks remain mandatory:** Repositories failing origin verification (`identity-error`) are left untouched.
- **Other pull errors are unchanged:** Network, authentication, or missing-upstream errors continue to report `pull-error` and exit with code `1`.
- **Submodules:** After a successful reset, `git submodule update --init --recursive` runs to align submodule pointers with the new `HEAD`.
- **Summary & exit code:** Completed resets count toward `updated` (and `branch-drift` if the repository was also checked out from a non-default branch). Dry-run previews (`[would-reset: ...]`) do not increment `updated` or `errors` and exit with code `0`.

`--reset-diverged` is only available with default sync mode (cannot be combined with `--clone` or `--status`) and does not accept `--force` on its own.

### Ignored Content Cleanup

Pass `--clean` to remove build products, caches, and other ignored content left behind in managed repositories. Cleanup is non-interactive and is the final step for each repository: its normal clone, fetch, dirty-state, checkout, and pull work completes first, then its ignored content is inspected and cleaned before ghorgsync starts the next repository. It applies to dirty repositories too; only ignored content is selected, so tracked files and non-ignored untracked files are retained.

Ignored paths are identified with:

```
git ls-files -z --others --ignored --exclude-standard
```

The NUL-delimited form safely handles unusual file names. The explicit `--clean` flag authorizes removal without prompting. Before deletion, ghorgsync reports the number of files and bytes selected. `--force` remains accepted with `--clean` for compatibility and is not required. Use `--dry-run` to report the same counts without changing files; it takes precedence over `--force`.

At normal verbosity, each repository shows the aggregate cleanup plan before removal. Failures are reported separately; the plan is not a count of successful removals. Normal sync still runs with `--clean --dry-run`; only cleanup deletion is suppressed. `--verbose` additionally prints every ignored path that would be removed in a dry run, or every path after it is deleted during a real cleanup.

### Non-Destructive Guarantees

**ghorgsync** enforces hard constraints that must never be violated:

- **Never deletes directories by default:** unknown folders and excluded-but-present repos are reported but left untouched. Explicit removal options are the exceptions: `--delete-archived` removes only verified archived clones as described below; `--clean` removes only Git-ignored files and directories inside managed repositories without prompting.
- **Never discards local changes during sync:** dirty repos are skipped for checkout/pull operations. Explicit `--delete-archived --force` authorizes deleting local work in eligible archived clones.
- **Never runs destructive git commands by default:** no `git reset --hard`, no `git clean -fd`, no force checkouts. Explicit `--reset-diverged` is the sole exception and runs `git reset --hard origin/<default>` only on clean, identity-verified repositories whose default branch has truly diverged (`ahead > 0` and `behind > 0`).
- In default sync, `fetch` is performed only after repository identity is verified.
- `git submodule update --init --recursive` (without `--force`) is safe and will not overwrite local changes inside submodule directories.

## Submodule Support

**ghorgsync** handles repositories that contain git submodules:

- **Clone:** new repositories are cloned with `--recurse-submodules` so submodules are initialized immediately.
- **Existing repositories:** `git submodule update --init --recursive` is run after every fetch, before the dirty check. This ensures that uninitialized submodule directories are initialized and do not appear as untracked files causing a false dirty state.
- **After pull:** `git submodule update --init --recursive` is run again after a successful pull to update submodule pointers to the commits referenced by the new parent-repo state.

If submodule initialization fails (for example, due to a network error fetching a submodule remote), the error is reported as a `submodule-error` and processing of that repository stops. Other repositories continue normally.

## Output Semantics

### Quiet Default

By default, **ghorgsync** only prints:

- **Worker limit:** `workers: N` at startup
- **Actions taken:** cloned, updated, branch checkout/pull
- **Findings:** dirty repos, branch drift, workspaces, unknown folders, excluded-but-present, collisions, errors
- **Summary line:** counts for all categories

Repositories that are already up to date with no notable events produce no output.

When stdout is a TTY, a live progress bar is shown during repository processing. The progress bar uses the `repo` label with a padded counter, a smooth Unicode block bar that spans the terminal width, and a percentage indicator. If an action or finding needs to be logged, the progress line is temporarily cleared, the log message is printed, and the progress bar is redrawn beneath it so the progress indicator remains at the bottom of the active output.

The live progress bar can be suppressed with `--no-progress` without affecting any other output. This is useful when stdout is a TTY but the output is being captured by a script, CI pipeline, or another program that does not need the re-drawn percentage lines.

### Verbose Mode

Use `--verbose` to emit diagnostic details about runtime operations, including:

- GitHub API interactions (request method/URL and response status, including pagination steps)
- Local git commands executed for each repository interaction, active-command elapsed and inactivity diagnostics every 30 seconds, and the corresponding exit code and structured result values
- Additional high-level processing details, such as repository inclusion/exclusion counts

Repeat the flag (`--verbose --verbose`) to enable **trace-level** output, which additionally includes:

- Live raw git command output (stdout/stderr from every git invocation, when non-empty)
- Full GitHub API response bodies

Authentication secrets are never printed in verbose or trace output. Authorization tokens are not logged, and sensitive URL query parameters are redacted.

### Color Control

Output uses ANSI color codes to signal status categories when stdout is a TTY. Color improves readability but text labels are always present so output remains legible without color.

The live progress bar uses the same color settings and is only rendered as an updating line when stdout is a TTY. It adapts to the terminal width, using smooth Unicode block characters for fractional progress. Non-TTY output remains line-oriented for scripting/log capture.

Color can be disabled by:

- Passing `--no-color`
- Setting the `NO_COLOR` environment variable (any value)

## Exit Codes

| Code | Meaning |
|---|---|
| `0` | Command completed successfully, including runs with audit findings (dirty repos, branch drift, workspaces, unknown folders, missing config dotfile) |
| `1` | Invalid argument combinations, configuration errors, authentication/API failures, repository operation or cleanup failures, collisions reported in any mode, or signal cancellation |
| `2` | Invalid flag syntax or unknown flags |

Dirty repositories, branch drift, workspaces, unknown folders, and protected archived clones are findings rather than command failures. Repository operation errors are counted and cause exit code `1` after other repositories finish.

In default and clone modes, `total` is the number of included, non-empty GitHub repositories, even when a mode skips some of them. In status mode, `total` counts existing managed repositories checked. Status summaries include `errors`, default summaries include `workspaces` when nonzero, and all modes include `empty` when nonzero. Dirty repositories take precedence over branch drift in summary counts; their branch difference is still shown in the repository report.

## Local Directory Classification

**ghorgsync** inspects immediate child entries of the current working directory (non-recursive) and classifies each one:

| Classification | Description |
|---|---|
| **Managed** | Corresponds to an included GitHub repository. Cloned if missing; synced/audited if present. |
| **Workspace** | A linked Git worktree belonging to a managed repository in the same directory. Reported as informational and left untouched (no fetch, checkout, pull, or cleanup). |
| **Unknown** | A directory that matches neither an included repository nor an archived/name exclusion. Local folders without Git metadata may appear here after visibility or empty-repository filtering. |
| **Excluded-but-present** | A directory matching an archived repository exclusion or an `exclude_repos` pattern, even if that name is absent from GitHub discovery. The reason is reported; retained unless explicitly eligible for `--delete-archived`. |
| **Collision** | A managed repo path is a regular file or lacks a `.git` directory (including linked worktrees occupying a managed repo's path), or a visible local Git repository (including a linked worktree whose parent is not a managed repository in this directory) is absent from included discovery and archive/name exclusions. Reported and skipped. |

{: .highlight }
Hidden entries (starting with `.`) are skipped during scanning. Included repositories with names that start with a dot are processed normally. Hidden excluded folders are skipped.

Before processing an existing managed repository in default or status mode, ghorgsync verifies that its origin matches the owner and repository name supplied by GitHub. HTTPS (`https://github.com/OWNER/REPO`), SCP-style SSH (`git@github.com:OWNER/REPO`), and SSH URLs (`ssh://git@github.com/OWNER/REPO`) are accepted, with an optional `.git` suffix and case-insensitive owner/name matching. Custom SSH host aliases, local paths, and other URL forms cannot be verified and are rejected. Mismatch errors identify the expected owner/repository without printing the actual origin URL, which could contain credentials. An `identity-error` leaves the repository untouched, skips cleanup even with `--clean`, and causes exit code `1`. Clone-only mode does not inspect existing managed repositories.

Visible local Git repositories whose folder names are not included in discovery or an explicit archive/name exclusion are reported as collisions and left untouched in all modes. This includes repositories unavailable to the current credentials or omitted by visibility/empty-repository filtering; ghorgsync cannot establish their membership from discovery. Ordinary unknown folders remain warnings. Explicitly excluded repositories remain excluded findings.

An exception is made for **workspaces** (Git linked worktrees) created alongside managed repositories in the same sync directory. A directory is recognized as a workspace when its `.git` file points to `<managed-repo>/.git/worktrees/<id>` for a managed repository present in the same folder and that worktree metadata directory's `gitdir` file points back to the workspace's `.git` file. Recognized workspaces are reported in default mode as `folder <name> [workspace: <managed-repo>]`, counted in `workspaces: N` when nonzero, left completely untouched, and do not cause errors or exit code `1`. Linked worktrees belonging to external, unmanaged, or excluded repositories, as well as stale or invalid `.git` files, remain collisions.

## Archived Repositories

GitHub repositories can be archived, making them read-only. **ghorgsync** treats archived repositories based on the `include_archived` configuration setting:

- **Default (`include_archived: false`):** Archived repositories are ignored entirely. They are not cloned and are not synced. If a local directory exists for an archived repository, it is classified as **excluded-but-present** and reported as `[excluded: archived; local folder retained]`. Name exclusions report `[excluded: name matches exclude_repos; local folder retained]`.
- **Opt-in (`include_archived: true`):** Archived repositories are treated like any other repository — cloned if missing, and synced (fetch/audit) if present.

### Deleting Local Archived Clones

Use `ghorgsync --delete-archived --dry-run` to preview eligible local folders, then `ghorgsync --delete-archived` to delete them without prompting. `--force` explicitly authorizes removal of protected local content and unpublished history; `--dry-run` takes precedence over `--force`.

This option requires `include_archived: false` (the default) and cannot be combined with `--clone`, `--status`, or `--clean`. Normal sync still runs for included repositories, including during a deletion dry run; the dry run suppresses archived-folder deletion only. GitHub discovery must succeed. Only folders classified as excluded because GitHub identifies their repository as archived are candidates. Unknown folders, name exclusions alone, and repositories filtered out by visibility are never deletion candidates.

Each candidate must be an immediate visible child of the sync root, a real directory with a normal `.git` directory, and have an origin matching the GitHub repository. Symlinks, linked worktrees, repositories with linked worktrees, shallow clones, object alternates, grafts, and unexpected repository roots are retained. Without `--force`, submodules, staged or unstaged changes, non-ignored untracked files, and index flags that hide changes also prevent deletion. Git-ignored content (such as build output, caches, and editor settings) does not block deletion and is removed along with the archived clone. No additional flag is required.

Without `--force`, the command fetches the API-provided clone URL into a temporary bare repository and verifies that all commits reachable from local refs, HEAD, and reflogs are reachable from the freshly fetched GitHub branches. Local-only branches, stashes, tags, or reflog history therefore prevent deletion when they contain unpublished commits. Without `--force`, protected local content/history retains the folder and the reason is reported. Fetches do not modify the candidate clone. Inspection is repeated immediately before deletion, and a replaced directory is rejected. Avoid editing candidates concurrently with deletion: inspection and filesystem removal cannot form an atomic transaction.

With `--delete-archived --force`, tracked changes, non-ignored untracked files, submodule content, index flags hiding changes, stashes, and unpublished commits do not prevent deletion. Content and history inspection (including the verification fetch) is skipped. This can permanently discard local work. GitHub archive eligibility, path containment, normal clone layout, origin identity, and symlink/linked-worktree safeguards remain mandatory. `--force --dry-run` previews this same forced eligibility without deleting folders. Neither mode reads stdin or asks for confirmation.

Output identifies folders that would be deleted, were deleted, or were retained, followed by deletion totals. Successfully deleted folders are removed from the `excluded-but-present` summary count. Protected local changes and unpublished history count as retained folders rather than errors. History messages identify stashes and reflogs as possible blockers. Failed inspection commands still increment the error counter. Default runs retain all excluded folders.

## Empty (Uninitialized) Repositories

A GitHub repository that has never had any commits pushed to it is considered *empty*. **ghorgsync** detects empty repositories in two steps. A non-zero `size` in the GitHub API response guarantees the repository has git history, so no further check is made. A `size` of `0` is ambiguous — the field is reported in KB and truncates, so a repository initialized at creation with just a README also reports `0`, and `default_branch` cannot disambiguate because GitHub sets it at creation even for repositories with no commits — so **ghorgsync** makes one additional call to the commits endpoint for such repositories: a `409` response ("Git Repository is empty") marks the repository as empty, while any other outcome leaves it included so a transient failure never suppresses a clone.

Empty repositories receive no individual empty-repository message — they are not cloned, not synced, and do not count towards the total. When one or more empty repositories are encountered, the final summary line includes an `empty: N` counter. They receive no clone or sync action; a visible local folder may still be reported as unknown (without Git metadata) or as a collision (with Git metadata) during directory auditing.

This detection requires at most one additional API call per zero-size repository; repositories with a non-zero size need no extra calls.

## Organization Visibility

Organization discovery requests `GET /orgs/{organization}/repos?type=all` and follows pagination to retrieve all repositories accessible to the current credentials. GitHub's `visibility` metadata distinguishes public, private, and internal repositories. Internal repositories are included by default and use the `include_private` setting: `include_private: false` excludes both private and internal repositories, while `include_public: false` keeps private and internal repositories. The legacy `private` flag is also honored when visibility metadata is absent.

Internal visibility is available only to organizations associated with a GitHub enterprise. Credentials must have access to the repositories; ghorgsync cannot discover repositories that GitHub omits for the current token. Empty internal repositories follow the same empty-repository skipping rules described above.

## User Mode and Private Repositories

When `user` is set in the configuration, **ghorgsync** automatically detects whether the configured username matches the authenticated token owner:

- **Matching user (case-insensitive):** `GET /user/repos?affiliation=owner` is called, which returns repositories owned by the authenticated user, including private repositories when `include_private` is `true` (the default). Repositories available only through collaboration or organization membership are not included.
- **Different user:** `GET /users/{username}/repos` is called, which returns only public repositories for that user. If `include_private` is `true` (or not explicitly set), a verbose-level warning is emitted to indicate that private repositories cannot be fetched for a third-party user account.

This detection happens at runtime on each invocation using a cached call to `GET /user`.

## Branch Drift

A repository is in *branch drift* when its current branch differs from the default branch (as defined by GitHub metadata). Default branch names are per-repository and are never assumed.

- **Dirty repo with drift:** reported as informational; no automatic correction since checkout is unsafe.
- **Clean repo with drift:** the default branch is checked out and pulled; the correction is logged.

## Dirty Repository Reporting

When a repository has a dirty working tree, the output includes:

- Repository name
- Current branch and default branch
- Indication that checkout/pull was skipped
- List of changed file paths with staged/unstaged distinction
- Line-count summary (additions/deletions) when available
