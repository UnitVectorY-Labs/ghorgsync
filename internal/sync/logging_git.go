package sync

import (
	"strings"

	"github.com/UnitVectorY-Labs/ghorgsync/internal/model"
)

// LoggingGitRunner decorates a GitRunner with verbose command diagnostics.
// Before each operation it emits "git cmd: <command>" and afterward
// "git exit: 0" on success or "git exit: 1 error=<message>" on failure,
// along with any structured result values.
type LoggingGitRunner struct {
	next GitRunner
	logf func(string, ...any)
}

// NewLoggingGitRunner wraps a GitRunner and emits command diagnostics via logf.
// If logf is nil the original runner is returned unwrapped.
func NewLoggingGitRunner(next GitRunner, logf func(string, ...any)) GitRunner {
	if logf == nil {
		return next
	}
	return &LoggingGitRunner{next: next, logf: logf}
}

func (g *LoggingGitRunner) Clone(url, dest string) error {
	g.logf("git cmd: git clone --recurse-submodules %s %s --progress", url, dest)
	if err := g.next.Clone(url, dest); err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return err
	}
	g.logf("git exit: 0")
	return nil
}

func (g *LoggingGitRunner) Fetch(repoDir string) error {
	g.logf("git cmd: git -C %s fetch --all --prune --progress", repoDir)
	if err := g.next.Fetch(repoDir); err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return err
	}
	g.logf("git exit: 0")
	return nil
}

func (g *LoggingGitRunner) SubmoduleUpdate(repoDir string) error {
	g.logf("git cmd: git -C %s submodule update --init --recursive --progress", repoDir)
	if err := g.next.SubmoduleUpdate(repoDir); err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return err
	}
	g.logf("git exit: 0")
	return nil
}

func (g *LoggingGitRunner) CurrentBranch(repoDir string) (string, error) {
	g.logf("git cmd: git -C %s rev-parse --abbrev-ref HEAD", repoDir)
	branch, err := g.next.CurrentBranch(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return "", err
	}
	g.logf("git exit: 0 branch=%q", branch)
	return branch, nil
}

func (g *LoggingGitRunner) IsDirty(repoDir string) (bool, []model.DirtyFile, error) {
	g.logf("git cmd: git -C %s status --porcelain", repoDir)
	dirty, files, err := g.next.IsDirty(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return false, nil, err
	}
	g.logf("git exit: 0 dirty=%t files=%d", dirty, len(files))
	return dirty, files, nil
}

func (g *LoggingGitRunner) DiffStats(repoDir string) (int, int, error) {
	g.logf("git cmd: git -C %s diff --cached --numstat", repoDir)
	g.logf("git cmd: git -C %s diff --numstat", repoDir)
	additions, deletions, err := g.next.DiffStats(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return 0, 0, err
	}
	g.logf("git exit: 0 additions=%d deletions=%d", additions, deletions)
	return additions, deletions, nil
}

func (g *LoggingGitRunner) Checkout(repoDir, branch string) error {
	g.logf("git cmd: git -C %s checkout %s", repoDir, branch)
	if err := g.next.Checkout(repoDir, branch); err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return err
	}
	g.logf("git exit: 0")
	return nil
}

func (g *LoggingGitRunner) PullFF(repoDir string) (bool, error) {
	g.logf("git cmd: git -C %s pull --ff-only --progress", repoDir)
	updated, err := g.next.PullFF(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return false, err
	}
	g.logf("git exit: 0 updated=%t", updated)
	return updated, nil
}

func (g *LoggingGitRunner) AheadBehind(repoDir, remoteRef string) (int, int, error) {
	g.logf("git cmd: git -C %s rev-list --left-right --count HEAD...%s", repoDir, remoteRef)
	ahead, behind, err := g.next.AheadBehind(repoDir, remoteRef)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return 0, 0, err
	}
	g.logf("git exit: 0 ahead=%d behind=%d", ahead, behind)
	return ahead, behind, nil
}

func (g *LoggingGitRunner) ShortRev(repoDir, rev string) (string, error) {
	g.logf("git cmd: git -C %s rev-parse --short %s", repoDir, rev)
	sha, err := g.next.ShortRev(repoDir, rev)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return "", err
	}
	g.logf("git exit: 0 rev=%q", sha)
	return sha, nil
}

func (g *LoggingGitRunner) ResetHard(repoDir, remoteRef string) error {
	g.logf("git cmd: git -C %s reset --hard %s", repoDir, remoteRef)
	if err := g.next.ResetHard(repoDir, remoteRef); err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return err
	}
	g.logf("git exit: 0")
	return nil
}

func (g *LoggingGitRunner) RemoteURL(repoDir string) (string, error) {
	g.logf("git cmd: git -C %s remote get-url origin", repoDir)
	remote, err := g.next.RemoteURL(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return "", err
	}
	g.logf("git exit: 0 remote=%q", remote)
	return remote, nil
}

func (g *LoggingGitRunner) StatusShort(repoDir string) (string, error) {
	g.logf("git cmd: git -C %s -c color.status=always status --short", repoDir)
	status, err := g.next.StatusShort(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return "", err
	}
	lines := 0
	if trimmed := strings.TrimSpace(status); trimmed != "" {
		lines = len(strings.Split(trimmed, "\n"))
	}
	g.logf("git exit: 0 lines=%d", lines)
	return status, nil
}

func (g *LoggingGitRunner) IgnoredPaths(repoDir string) ([]string, error) {
	g.logf("git cmd: git -C %s ls-files -z --others --ignored --exclude-standard", repoDir)
	paths, err := g.next.IgnoredPaths(repoDir)
	if err != nil {
		g.logf("git exit: 1 error=%q", err.Error())
		return nil, err
	}
	g.logf("git exit: 0 ignored-paths=%d", len(paths))
	return paths, nil
}
