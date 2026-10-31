---
layout: default
title: Examples
nav_order: 4
permalink: /examples
---

# Examples
{: .no_toc }

## Table of Contents
{: .no_toc .text-delta }

- TOC
{:toc}

---

## Configuration Examples

### Tune Parallel Processing

The default concurrency is four times the number of logical CPUs on the machine, capped at 32 workers. Override it for a single run:

```bash
ghorgsync --workers 4
```

Or set a shell default, with an optional per-run override:

```bash
export GHORGSYNC_WORKERS=4
ghorgsync
ghorgsync --workers 1
```

The last command processes repositories sequentially even though the environment specifies four workers. Use `ghorgsync --workers 4 --verbose` to see elapsed times and repository-labeled diagnostics. `--clean` always processes repositories sequentially. See [Repository Concurrency](USAGE.md#repository-concurrency) for precedence and output behavior.

### Basic Organization Configuration

Sync all accessible repositories (public, private, and internal) in an organization:

```yaml
organization: my-org
```

### Basic User Configuration

Sync all repositories for a GitHub user account:

```yaml
user: my-username
```

### Use a Specific GitHub Login

Sync a work organization with an already logged-in work account, then restore the previously active CLI account:

```yaml
organization: my-work-org
auth_user: my-work-login
auth_switch_back: true
```

Omit `auth_switch_back` (or set it to `false`) to leave the work account active after the run. If it is already active, neither setting causes a switch. `auth_user` also works with `user`:

```yaml
user: my-personal-login
auth_user: my-personal-login
```

Unset `GH_TOKEN` and `GITHUB_TOKEN` when using `auth_user`. See [Multiple GitHub Accounts](USAGE.md#multiple-github-accounts) for authentication requirements and error behavior.

### Public Repositories Only

Exclude private and internal repositories from syncing:

```yaml
organization: my-org
include_private: false
```

This works the same way for user accounts:

```yaml
user: my-username
include_private: false
```

### With Exclusion Patterns

Exclude specific repos by exact name and regex patterns:

```yaml
organization: my-org
exclude_repos:
  - "^legacy-repo$"
  - "^sandbox-"
  - "-archive$"
  - "^test-.*-tmp$"
```

This configuration excludes:

- `legacy-repo` (exact match)
- Any repo starting with `sandbox-` (e.g., `sandbox-experiments`)
- Any repo ending with `-archive` (e.g., `old-service-archive`)
- Any repo matching `test-*-tmp` (e.g., `test-api-tmp`)

### Including Archived Repositories

By default, archived repositories are ignored. To include them:

```yaml
organization: my-org
include_archived: true
```

With this setting, archived repositories are cloned and synced like any other repository. Without it (the default), archived repositories are skipped and any existing local directories for them are reported as `[excluded: archived; local folder retained]`.

## Example Output

The examples below show the stable log lines and summary output. In an interactive terminal (TTY), **ghorgsync** also renders a live progress bar during repository processing. The progress bar uses smooth Unicode block characters and scales to the terminal width:

```
  repo   3/10 [█████████████████▋                                         ]  30%
```

The startup `workers: N` line and transient progress line are omitted from the remaining examples below for readability.

### Clean Run

When all repositories are already up to date and on their default branches, **ghorgsync** produces minimal output:

```
Summary:
  total: 5 | cloned: 0 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

### Cloned Repositories

When new repositories are found in the organization that don't exist locally:

```
  repo my-app [cloned]
  repo api-service [cloned]

Summary:
  total: 5 | cloned: 2 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

### Updated Repositories

When existing repositories have new commits on their default branch:

```
  repo api-service [updated]

Summary:
  total: 5 | cloned: 0 | updated: 1 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

### Dirty Repository

When a repository has staged or unstaged changes, checkout and pull are skipped:

```
  repo web-frontend [dirty] on feature-branch (default: main)
       checkout/pull skipped due to dirty working tree
       [unstaged] src/index.ts
       [staged] package.json
       +15 -3 lines

Summary:
  total: 5 | cloned: 0 | updated: 0 | dirty: 1 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

The output shows:

- The current branch and default branch
- Why checkout/pull was skipped
- Each changed file with its staged/unstaged status
- A summary of line additions and deletions

### Branch Drift Detected and Corrected

When a clean repository is not on its default branch, **ghorgsync** checks out the default branch and pulls:

```
  repo docs-site [branch-drift: checked out main, updated]

Summary:
  total: 5 | cloned: 0 | updated: 1 | dirty: 0 | branch-drift: 1 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

If the repository was dirty and on the wrong branch, drift is reported but no correction is made:

```
  repo docs-site [dirty] on feature-docs (default: main)
       checkout/pull skipped due to dirty working tree
       [unstaged] docs/guide.md
       +8 -2 lines

Summary:
  total: 5 | cloned: 0 | updated: 0 | dirty: 1 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

### Unknown Folder Warning

When an ordinary folder without Git metadata does not correspond to any repository in the organization:

```
  folder scratch-notes [unknown]

Summary:
  total: 5 | cloned: 0 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 1 | excluded-but-present: 0 | errors: 0
```

A local Git repository outside included discovery is an error instead:

```
  repo personal-project [collision] local git repository is not included in GitHub discovery; left untouched
```

A folder named like an included repository whose origin points to a different owner or repository is also left untouched:

```
  repo api-service [identity-error] origin does not match GitHub repository my-org/api-service; repository left untouched
```

Both cases increment `errors` and cause exit code `1`. Explicit archive/name exclusions remain retained findings.

### Workspace (Linked Worktree)

When a linked Git worktree for a managed repository in the same directory exists alongside the repositories, it is flagged as a workspace and left untouched without incrementing `errors`:

```
  folder api-service-feature [workspace: api-service]

Summary:
  total: 5 | cloned: 0 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0 | workspaces: 1
```

Worktrees whose parent repository is outside the sync directory or not a managed repository remain reported as collisions.

### Excluded-but-Present Warning

When a directory exists locally for a repository that is excluded by configuration:

```
  repo old-tool [excluded: name matches exclude_repos; local folder retained]

Summary:
  total: 5 | cloned: 0 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 1 | errors: 0
```

### Combined Output

A typical run with multiple findings:

```
  repo my-app [cloned]
  repo api-service [updated]
  repo web-frontend [dirty] on feature-branch (default: main)
       checkout/pull skipped due to dirty working tree
       [unstaged] src/index.ts
       [staged] package.json
       +15 -3 lines
  repo docs-site [branch-drift: checked out main, updated]
  folder scratch-notes [unknown]
  repo old-tool [excluded: name matches exclude_repos; local folder retained]

Summary:
  total: 8 | cloned: 1 | updated: 2 | dirty: 1 | branch-drift: 1 | unknown: 1 | excluded-but-present: 1 | errors: 0
```

### Clone-Only Mode

Using `--clone` to quickly clone only missing repositories without processing existing ones:

```
$ ghorgsync --clone
  repo new-service [cloned]
  repo new-library [cloned]

Summary:
  total: 10 | cloned: 2 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

When all repositories are already cloned locally, `--clone` prints only startup information and a summary:

```
$ ghorgsync --clone

Summary:
  total: 10 | cloned: 0 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

This mode skips all per-repository processing (fetch, dirty check, checkout, pull) and unknown/excluded folder auditing, making it significantly faster when you only need to pull down new repositories.

### Status Mode

Using `--status` to check which repositories are dirty or not on their default branch:

```
$ ghorgsync --status
  repo web-frontend [dirty] on feature-branch (default: main)
        M src/index.ts
       ?? new-file.txt
  repo docs-site [branch-drift] on feature-docs (default: main)

Summary:
  total: 10 | dirty: 1 | branch-drift: 1 | errors: 0
```

The file status lines show the output of `git status --short` with its native color coding. The two-character prefix (`M`, `??`, `A`, etc.) follows git's standard format where the first column indicates staged changes and the second column indicates unstaged changes.

When all repositories are clean and on their default branches, `--status` produces minimal output:

```
$ ghorgsync --status

Summary:
  total: 10 | dirty: 0 | branch-drift: 0 | errors: 0
```

A dirty repository on a non-default branch is reported as dirty (not branch-drift):

```
$ ghorgsync --status
  repo web-frontend [dirty] on feature-branch (default: main)
        M src/index.ts
       A  staged-file.ts

Summary:
  total: 10 | dirty: 1 | branch-drift: 0 | errors: 0
```

Path collisions and unrelated local Git repositories are still reported as errors.

This mode performs no git operations that modify repositories — no fetch, checkout, or pull. It is purely read-only and safe to run at any time.

### Ignored Content Cleanup

Use `--clean` after the normal sync to remove ignored build artifacts and caches. The explicit flag authorizes deletion without prompting:

```
$ ghorgsync --clean
  repo web-frontend [updated]
  repo web-frontend [cleanup: 42 files, 18.4 MiB would be removed]

Summary:
  total: 10 | cloned: 0 | updated: 1 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

Preview ignored-content removal without prompting (normal sync still runs):

```
$ ghorgsync --clean --dry-run
  repo web-frontend [cleanup: 42 files, 18.4 MiB would be removed (dry-run)]
```

`--clean` runs non-interactively; `--force` is not required. Add `--verbose` to either command to list every path that would be removed (dry run) or that was removed (cleanup).

### Resetting Diverged Default Branches

When a remote repository's default branch history was rewritten (force-pushed), a normal run reports `[pull-error]`. Preview which clean repositories would be reset without modifying any branch refs (normal sync still runs):

```
$ ghorgsync --reset-diverged --dry-run
  repo api-service [would-reset: main dd1a36a -> ede04b6 (ahead 1, behind 1) (dry-run)]

Summary:
  total: 10 | cloned: 0 | updated: 0 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

Reset those clean, diverged default branches to match `origin`:

```
$ ghorgsync --reset-diverged
  repo api-service [reset: main dd1a36a -> ede04b6 (ahead 1, behind 1)]

Summary:
  total: 10 | cloned: 0 | updated: 1 | dirty: 0 | branch-drift: 0 | unknown: 0 | excluded-but-present: 0 | errors: 0
```

Dirty repositories and local default branches that are purely ahead of `origin` (`behind == 0`) are never reset. See [Resetting Diverged Branches](USAGE.md#resetting-diverged-branches) for all safety rules.

## Troubleshooting

### Missing Dotfile

If you run **ghorgsync** in a directory without a `.ghorgsync` file:

```
No .ghorgsync configuration file found in current directory. Nothing to do.
```

The command exits with code `0`. Create a `.ghorgsync` file with either an `organization` or `user` field to proceed.

### Authentication Errors

If no GitHub token is available and the `gh` CLI is not authenticated:

```
  system authentication GitHub API auth error (HTTP 401): check your token
```

Fix by setting a token or authenticating with `gh`:

```bash
export GITHUB_TOKEN=ghp_your_token_here
# or
gh auth login
```

### Configuration Errors

If the configuration file is invalid:

```
config error: one of organization or user is required
```

```
config error: organization and user are mutually exclusive; specify one but not both
```

```
config error: invalid exclude_repos pattern "[bad-regex": error parsing regexp: missing closing ]: `[bad-regex`
```

```
config error: both include_public and include_private are false; no repositories would be included
```

These errors exit with code `1`. Fix the `.ghorgsync` file and re-run.

### Repositories with Submodules

Repositories that contain git submodules are handled automatically. On clone, submodules are initialized via `--recurse-submodules`. For existing repositories, `git submodule update --init --recursive` is run after every fetch so that uninitialized submodule directories do not appear as untracked files and cause a false dirty report.

If a submodule remote is unreachable, the repository is reported as a `submodule-error`:

```
  repo my-app [submodule-error] git submodule update: ...
```

Fix the underlying submodule remote issue (network access, SSH keys, token scope) and re-run.

## Delete Archived Local Clones

With `include_archived` omitted or set to `false`, preview archived folders:

```sh
ghorgsync --delete-archived --dry-run
```

Eligible folders print `[archived: would delete local folder (dry-run)]`. Unsafe candidates print the reason they are retained. Included repositories still undergo normal sync.

After reviewing the preview, delete eligible clones without prompting:

```sh
ghorgsync --delete-archived
```

To also delete clones containing protected local work or unpublished history, use `ghorgsync --delete-archived --force`. Ignored files are removed with the archived clone. Without `--force`, tracked changes, non-ignored untracked files, submodules, and unpublished commits prevent removal. `--force` overrides these protections but preserves path and repository identity checks. Neither form prompts. See [Archived Repositories](USAGE.md#archived-repositories) for all safety checks.

## Diagnosing Git Waits

Show each active operation's elapsed time and time without output every 30 seconds.
The default two-minute inactivity watchdog remains enabled:

```bash
ghorgsync --verbose
```

Stream raw Git output as it arrives:

```bash
ghorgsync --verbose --verbose
```

Allow five minutes without output instead of the default two minutes:

```bash
ghorgsync --git-idle-timeout 5m --verbose
```

Output restarts the inactivity timer, so a progressing command can run for hours.
Silent work can still be legitimate; see [Git Output Inactivity](USAGE.md#git-output-inactivity).
To disable the default watchdog or a timeout set in the environment for one run:

```bash
ghorgsync --git-idle-timeout 0
```
