package sync

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/UnitVectorY-Labs/ghorgsync/internal/model"
)

// GitRunner executes git commands. Abstracted for testability.
type GitRunner interface {
	Clone(url, dest string) error
	Fetch(repoDir string) error
	SubmoduleUpdate(repoDir string) error
	CurrentBranch(repoDir string) (string, error)
	IsDirty(repoDir string) (bool, []model.DirtyFile, error)
	DiffStats(repoDir string) (int, int, error) // additions, deletions
	Checkout(repoDir, branch string) error
	PullFF(repoDir string) (bool, error) // returns true if changes were pulled
	AheadBehind(repoDir, remoteRef string) (int, int, error)
	ShortRev(repoDir, rev string) (string, error)
	ResetHard(repoDir, remoteRef string) error
	RemoteURL(repoDir string) (string, error)
	StatusShort(repoDir string) (string, error) // returns colorized short status output
	IgnoredPaths(repoDir string) ([]string, error)
}

// ExecGitRunner runs real git commands.
// When tracef is set, the raw output of each command is forwarded to it.
type ExecGitRunner struct {
	tracef func(string, ...any)
}

func (g *ExecGitRunner) tracefSafe(format string, args ...any) {
	if g.tracef != nil {
		g.tracef(format, args...)
	}
}

func (g *ExecGitRunner) Clone(url, dest string) error {
	cmd := exec.Command("git", "clone", "--recurse-submodules", url, dest)
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	if err != nil {
		return fmt.Errorf("git clone: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (g *ExecGitRunner) Fetch(repoDir string) error {
	cmd := exec.Command("git", "-C", repoDir, "fetch", "--all", "--prune")
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	if err != nil {
		return fmt.Errorf("git fetch: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (g *ExecGitRunner) SubmoduleUpdate(repoDir string) error {
	cmd := exec.Command("git", "-C", repoDir, "submodule", "update", "--init", "--recursive")
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	if err != nil {
		return fmt.Errorf("git submodule update: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (g *ExecGitRunner) CurrentBranch(repoDir string) (string, error) {
	cmd := exec.Command("git", "-C", repoDir, "rev-parse", "--abbrev-ref", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git current branch: %w", err)
	}
	branch := strings.TrimSpace(string(out))
	g.tracefSafe("git output: %s", branch)
	return branch, nil
}

func (g *ExecGitRunner) IsDirty(repoDir string) (bool, []model.DirtyFile, error) {
	// Use git status --porcelain to detect dirty state
	cmd := exec.Command("git", "-C", repoDir, "status", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return false, nil, fmt.Errorf("git status: %w", err)
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	files := ParseGitStatus(string(out))
	if len(files) == 0 {
		return false, nil, nil
	}
	return true, files, nil
}

func (g *ExecGitRunner) DiffStats(repoDir string) (int, int, error) {
	// Staged changes
	cmd := exec.Command("git", "-C", repoDir, "diff", "--cached", "--numstat")
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, nil // non-fatal
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	adds, dels := parseNumstat(string(out))

	// Unstaged changes
	cmd2 := exec.Command("git", "-C", repoDir, "diff", "--numstat")
	out2, err := cmd2.Output()
	if err != nil {
		return adds, dels, nil
	}
	if s := strings.TrimSpace(string(out2)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	a2, d2 := parseNumstat(string(out2))
	return adds + a2, dels + d2, nil
}

func parseNumstat(output string) (int, int) {
	var adds, dels int
	for line := range strings.SplitSeq(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// Binary files show "-" instead of numbers
		if fields[0] != "-" {
			if a, err := strconv.Atoi(fields[0]); err == nil {
				adds += a
			}
		}
		if fields[1] != "-" {
			if d, err := strconv.Atoi(fields[1]); err == nil {
				dels += d
			}
		}
	}
	return adds, dels
}

func (g *ExecGitRunner) Checkout(repoDir, branch string) error {
	cmd := exec.Command("git", "-C", repoDir, "checkout", branch)
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	if err != nil {
		return fmt.Errorf("git checkout %s: %s: %w", branch, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (g *ExecGitRunner) PullFF(repoDir string) (bool, error) {
	// Get current HEAD before pull
	headBefore := getHead(repoDir)

	cmd := exec.Command("git", "-C", repoDir, "pull", "--ff-only")
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	if err != nil {
		return false, fmt.Errorf("git pull --ff-only: %s: %w", strings.TrimSpace(string(out)), err)
	}

	headAfter := getHead(repoDir)
	return headBefore != headAfter, nil
}

func (g *ExecGitRunner) AheadBehind(repoDir, remoteRef string) (int, int, error) {
	cmd := exec.Command("git", "-C", repoDir, "rev-list", "--left-right", "--count", "HEAD..."+remoteRef)
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output: %s", s)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("git rev-list --left-right --count HEAD...%s: %s: %w", remoteRef, strings.TrimSpace(string(out)), err)
	}
	return parseAheadBehind(string(out))
}

func parseAheadBehind(output string) (int, int, error) {
	fields := strings.Fields(strings.TrimSpace(output))
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("unexpected rev-list count output %q", strings.TrimSpace(output))
	}
	ahead, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid ahead count %q: %w", fields[0], err)
	}
	behind, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid behind count %q: %w", fields[1], err)
	}
	return ahead, behind, nil
}

func (g *ExecGitRunner) ShortRev(repoDir, rev string) (string, error) {
	cmd := exec.Command("git", "-C", repoDir, "rev-parse", "--short", rev)
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output: %s", s)
	}
	if err != nil {
		return "", fmt.Errorf("git rev-parse --short %s: %s: %w", rev, strings.TrimSpace(string(out)), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (g *ExecGitRunner) ResetHard(repoDir, remoteRef string) error {
	cmd := exec.Command("git", "-C", repoDir, "reset", "--hard", remoteRef)
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	if err != nil {
		return fmt.Errorf("git reset --hard %s: %s: %w", remoteRef, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func getHead(repoDir string) string {
	cmd := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD")
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func (g *ExecGitRunner) RemoteURL(repoDir string) (string, error) {
	cmd := exec.Command("git", "-C", repoDir, "remote", "get-url", "origin")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git remote get-url: %w", err)
	}
	remote := strings.TrimSpace(string(out))
	g.tracefSafe("git output: %s", remote)
	return remote, nil
}

func (g *ExecGitRunner) StatusShort(repoDir string) (string, error) {
	cmd := exec.Command("git", "-C", repoDir, "-c", "color.status=always", "status", "--short")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		g.tracefSafe("git output:\n%s", s)
	}
	return string(out), nil
}

// IgnoredPaths returns ignored files and directories, using NUL delimiters so
// paths containing newlines are handled correctly.
func (g *ExecGitRunner) IgnoredPaths(repoDir string) ([]string, error) {
	cmd := exec.Command("git", "-C", repoDir, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files ignored: %w", err)
	}
	paths := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(paths) == 1 && paths[0] == "" {
		return nil, nil
	}
	g.tracefSafe("git output: %d ignored paths", len(paths))
	return paths, nil
}
