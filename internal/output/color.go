package output

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/term"
)

// ANSI color codes
const (
	reset   = "\033[0m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	blue    = "\033[34m"
	magenta = "\033[35m"
	cyan    = "\033[36m"
	gray    = "\033[90m"
	bold    = "\033[1m"

	clearLine = "\r\033[2K"
)

// Unicode block characters for smooth progress bar rendering (1/8 to 7/8 fill).
var partialBlocks = [8]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

const fullBlock = "█"

// defaultTerminalWidth is used when the actual terminal width cannot be determined.
const defaultTerminalWidth = 80

// minBarWidth is the minimum number of character cells for the progress bar content.
const minBarWidth = 10

type repoProgressState struct {
	active     bool
	live       bool
	total      int
	current    int
	totalWidth int // number of digits in total, for padding current
}

// getTerminalWidth returns the current terminal column count, or the default.
func getTerminalWidth() int {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return defaultTerminalWidth
	}
	return width
}

// digitCount returns the number of decimal digits in n (minimum 1).
func digitCount(n int) int {
	if n <= 0 {
		return 1
	}
	count := 0
	for n > 0 {
		count++
		n /= 10
	}
	return count
}

// Printer handles formatted output with optional color support. Public output
// methods are safe for concurrent use; complete messages and progress redraws
// share one lock. A Printer must not be copied after first use.
type Printer struct {
	mu           sync.Mutex
	color        bool
	verbosity    int // 0=quiet, 1=verbose, 2=trace
	interactive  bool
	noProgress   bool
	repoProgress repoProgressState
}

// NewPrinter creates a new Printer.
// color: whether to enable ANSI color output
// verbosity: 0=quiet, 1=verbose, 2=trace
// noProgress: when true, suppress the live progress bar even on a TTY
func NewPrinter(color bool, verbosity int, noProgress bool) *Printer {
	return &Printer{
		color:       color,
		verbosity:   verbosity,
		interactive: IsTerminalOutput(),
		noProgress:  noProgress,
	}
}

// IsTerminalOutput returns true when stdout is a terminal.
func IsTerminalOutput() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

// ShouldColor returns true if color output is enabled.
func ShouldColor() bool {
	// Honor NO_COLOR environment variable
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	return IsTerminalOutput()
}

func (p *Printer) colorize(color, text string) string {
	if !p.color {
		return text
	}
	return color + text + reset
}

func (p *Printer) withProgressSuspended(fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	redraw := p.clearLiveProgressLine()
	fn()
	if redraw {
		p.drawRepoProgressLine()
	}
}

func (p *Printer) clearLiveProgressLine() bool {
	if !p.repoProgress.active || !p.repoProgress.live {
		return false
	}
	fmt.Print(clearLine)
	return true
}

func (p *Printer) drawRepoProgressLine() {
	if !p.repoProgress.active || !p.repoProgress.live {
		return
	}
	fmt.Print(clearLine)
	fmt.Print(p.repoProgressLine())
}

func (p *Printer) repoProgressLine() string {
	return p.renderProgressLine(getTerminalWidth())
}

// renderProgressLine builds the progress line for a given terminal width.
// Layout:  repo  XX/YY [████████▋          ]  67%
func (p *Printer) renderProgressLine(termWidth int) string {
	total := p.repoProgress.total
	current := p.repoProgress.current

	if total <= 0 {
		total = 1
	}
	if current < 0 {
		current = 0
	}
	if current > total {
		current = total
	}

	percent := (current * 100) / total

	// Build the counter string: current is right-padded with spaces to match total width.
	tw := p.repoProgress.totalWidth
	if tw < 1 {
		tw = digitCount(total)
	}
	counterStr := fmt.Sprintf("%*d/%d", tw, current, total)

	// Fixed-width elements:
	//   "  " (2)  +  "repo" (4)  +  "  " (2)  +  counter  +  " " (1)
	//   +  "[" (1)  +  bar  +  "]" (1)  +  " " (1)  +  pct (4)
	counterWidth := tw + 1 + digitCount(total)
	fixedWidth := 2 + 4 + 2 + counterWidth + 1 + 1 + 1 + 1 + 4

	barWidth := max(termWidth-fixedWidth, minBarWidth)

	// Compute filled portion using eighths for smooth partial steps.
	filledEighths := 0
	if total > 0 {
		filledEighths = (current * barWidth * 8) / total
	}
	fullBlocks := filledEighths / 8
	partialEighths := filledEighths % 8
	emptyBlocks := barWidth - fullBlocks
	if partialEighths > 0 {
		emptyBlocks--
	}
	// Safety clamp
	if emptyBlocks < 0 {
		emptyBlocks = 0
	}

	// Build progress bar content.
	var bar strings.Builder
	bar.WriteString(strings.Repeat(fullBlock, fullBlocks))
	if partialEighths > 0 {
		bar.WriteString(partialBlocks[partialEighths])
	}
	bar.WriteString(strings.Repeat(" ", emptyBlocks))

	// Percentage color: green at 100%, yellow at 60%+, cyan otherwise.
	percentColor := cyan
	if percent >= 100 {
		percentColor = green
	} else if percent >= 60 {
		percentColor = yellow
	}

	// Assemble the line.
	var b strings.Builder
	b.WriteString("  ")
	b.WriteString(p.colorize(cyan, "repo"))
	b.WriteString("  ")
	b.WriteString(p.colorize(gray, counterStr))
	b.WriteString(" ")
	b.WriteString(p.colorize(gray, "["))
	b.WriteString(p.colorize(green, bar.String()))
	b.WriteString(p.colorize(gray, "]"))
	b.WriteString(" ")
	b.WriteString(p.colorize(percentColor, fmt.Sprintf("%3d%%", percent)))

	return b.String()
}

// StartRepoProgress starts a live progress line for repository processing.
func (p *Printer) StartRepoProgress(total int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if total <= 0 {
		p.repoProgress = repoProgressState{}
		return
	}
	p.repoProgress = repoProgressState{
		active:     true,
		live:       p.interactive && !p.noProgress,
		total:      total,
		current:    0,
		totalWidth: digitCount(total),
	}
	if p.repoProgress.live {
		p.drawRepoProgressLine()
	}
}

// AdvanceRepoProgress increments the repository progress bar by one.
func (p *Printer) AdvanceRepoProgress() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.repoProgress.active {
		return
	}
	if p.repoProgress.current < p.repoProgress.total {
		p.repoProgress.current++
	}
	if p.repoProgress.live {
		p.drawRepoProgressLine()
	}
}

// FinishRepoProgress renders the completed progress line and moves to the next line.
func (p *Printer) FinishRepoProgress() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.repoProgress.active {
		return
	}
	if p.repoProgress.current < p.repoProgress.total {
		p.repoProgress.current = p.repoProgress.total
	}
	if p.repoProgress.live {
		p.drawRepoProgressLine()
		fmt.Println()
	}
	p.repoProgress = repoProgressState{}
}

// Header prints a section header.
func (p *Printer) Header(text string) {
	p.withProgressSuspended(func() {
		fmt.Println(p.colorize(bold, text))
	})
}

// WorkerCount prints the effective worker limit at startup, even in quiet mode.
func (p *Printer) WorkerCount(count int) {
	p.withProgressSuspended(func() {
		fmt.Println(p.colorize(gray, fmt.Sprintf("  workers: %d", count)))
	})
}

// Verbose prints a message only in verbose mode (verbosity >= 1).
func (p *Printer) Verbose(format string, args ...any) {
	if p.verbosity < 1 {
		return
	}
	msg := fmt.Sprintf(format, args...)
	p.withProgressSuspended(func() {
		fmt.Println(p.colorize(gray, "  "+msg))
	})
}

// Trace prints a message only in trace mode (verbosity >= 2).
// Multi-line messages are indented line-by-line.
func (p *Printer) Trace(format string, args ...any) {
	if p.verbosity < 2 {
		return
	}
	msg := fmt.Sprintf(format, args...)
	p.withProgressSuspended(func() {
		for line := range strings.SplitSeq(strings.TrimRight(msg, "\n"), "\n") {
			fmt.Println(p.colorize(gray, "  "+line))
		}
	})
}

// RepoCloned prints a clone action.
func (p *Printer) RepoCloned(name string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(green, "[cloned]"))
	})
}

// RepoUpdated prints an update action.
func (p *Printer) RepoUpdated(name string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(green, "[updated]"))
	})
}

// RepoBranchDrift prints a branch drift finding with checkout action.
func (p *Printer) RepoBranchDrift(name, fromBranch, toBranch string, updated bool) {
	status := "[branch-drift: checked out " + toBranch + "]"
	if updated {
		status = "[branch-drift: checked out " + toBranch + ", updated]"
	}
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(yellow, status))
	})
}

// RepoReset prints a diverged default branch reset or dry-run preview.
func (p *Printer) RepoReset(name, branch, fromRev, toRev string, ahead, behind int, branchDrift, dryRun bool) {
	revDetail := ""
	if fromRev != "" && toRev != "" {
		revDetail = " " + fromRev + " -> " + toRev
	}
	counts := fmt.Sprintf(" (ahead %d, behind %d)", ahead, behind)

	var label string
	color := green
	if dryRun {
		color = yellow
		if branchDrift {
			label = fmt.Sprintf("[branch-drift: checked out %s, would-reset%s%s (dry-run)]", branch, revDetail, counts)
		} else {
			label = fmt.Sprintf("[would-reset: %s%s%s (dry-run)]", branch, revDetail, counts)
		}
	} else {
		if branchDrift {
			color = yellow
			label = fmt.Sprintf("[branch-drift: checked out %s, reset%s%s]", branch, revDetail, counts)
		} else {
			label = fmt.Sprintf("[reset: %s%s%s]", branch, revDetail, counts)
		}
	}

	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(color, label))
	})
}

// RepoDirty prints a dirty repo finding.
func (p *Printer) RepoDirty(name, currentBranch, defaultBranch string, files []DirtyFileInfo, additions, deletions int) {
	branchInfo := currentBranch
	if currentBranch != defaultBranch {
		branchInfo = currentBranch + " (default: " + defaultBranch + ")"
	}
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s on %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(yellow, "[dirty]"),
			branchInfo)
		fmt.Printf("       %s\n",
			p.colorize(yellow, "checkout/pull skipped due to dirty working tree"))

		// Print changed files
		for _, f := range files {
			label := ""
			if f.Staged && f.Unstaged {
				label = "staged+unstaged"
			} else if f.Staged {
				label = "staged"
			} else {
				label = "unstaged"
			}
			fmt.Printf("       %s %s\n",
				p.colorize(gray, "["+label+"]"),
				f.Path)
		}

		// Print line count summary
		if additions > 0 || deletions > 0 {
			fmt.Printf("       %s\n",
				p.colorize(gray, fmt.Sprintf("+%d -%d lines", additions, deletions)))
		}
	})
}

// RepoError prints a repo-level error.
func (p *Printer) RepoError(name, action string, err error) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(red, "["+action+"]"),
			p.colorize(red, err.Error()))
	})
}

// RepoCleanupPlanned reports ignored content selected for cleanup or dry-run.
func (p *Printer) RepoCleanupPlanned(name string, files int, size int64, dryRun bool) {
	verb := "removed"
	if dryRun {
		verb = "removed (dry-run)"
	}
	content := fmt.Sprintf("%d files, %s", files, formatBytes(size))
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(yellow, "[cleanup: "+content+" would be "+verb+"]"))
	})
}

func formatBytes(size int64) string {
	const unit = int64(1024)
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	value := float64(size)
	for _, suffix := range units {
		value /= float64(unit)
		if value < float64(unit) || suffix == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%d B", size)
}

// UnknownFolder prints an unknown folder finding.
func (p *Printer) UnknownFolder(name string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(magenta, "folder"),
			p.colorize(bold, name),
			p.colorize(yellow, "[unknown]"))
	})
}

// Workspace prints a recognized linked git worktree finding.
func (p *Printer) Workspace(name, parentRepo string) {
	label := "[workspace]"
	if parentRepo != "" {
		label = "[workspace: " + parentRepo + "]"
	}
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(magenta, "folder"),
			p.colorize(bold, name),
			p.colorize(cyan, label))
	})
}

// ExcludedButPresent prints an excluded-but-present finding.
func (p *Printer) ExcludedButPresent(name string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(magenta, "folder"),
			p.colorize(bold, name),
			p.colorize(yellow, "[excluded-but-present]"))
	})
}

// Collision prints a path collision finding.
func (p *Printer) Collision(name, detail string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(red, "[collision]"),
			detail)
	})
}

// SystemError prints a system-level error.
func (p *Printer) SystemError(context string, err error) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(red, "system"),
			p.colorize(bold, context),
			p.colorize(red, err.Error()))
	})
}

var statusColorCodes = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// RepoStatusDirty prints a dirty repo in status mode with colorized git status output.
func (p *Printer) RepoStatusDirty(name, currentBranch, defaultBranch, statusOutput string) {
	if !p.color {
		statusOutput = statusColorCodes.ReplaceAllString(statusOutput, "")
	}
	branchInfo := currentBranch
	if currentBranch != defaultBranch {
		branchInfo = currentBranch + " (default: " + defaultBranch + ")"
	}
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s on %s\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(yellow, "[dirty]"),
			branchInfo)
		// Print colorized git status output (already includes ANSI codes from git)
		for line := range strings.SplitSeq(strings.TrimRight(statusOutput, "\n"), "\n") {
			if line != "" {
				fmt.Printf("       %s\n", line)
			}
		}
	})
}

// RepoStatusBranchDrift prints a non-default branch finding in status mode.
func (p *Printer) RepoStatusBranchDrift(name, currentBranch, defaultBranch string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s on %s (default: %s)\n",
			p.colorize(cyan, "repo"),
			p.colorize(bold, name),
			p.colorize(yellow, "[branch-drift]"),
			currentBranch,
			defaultBranch)
	})
}

// StatusSummary prints the summary line for status mode.
func (p *Printer) StatusSummary(total, dirty, branchDrift, errors, empty int) {
	p.withProgressSuspended(func() {
		fmt.Println()
		fmt.Println(p.colorize(bold, "Summary:"))

		parts := []string{
			fmt.Sprintf("total: %d", total),
		}

		if dirty > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("dirty: %d", dirty)))
		} else {
			parts = append(parts, fmt.Sprintf("dirty: %d", dirty))
		}
		if branchDrift > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("branch-drift: %d", branchDrift)))
		} else {
			parts = append(parts, fmt.Sprintf("branch-drift: %d", branchDrift))
		}

		parts = append(parts, p.colorizeErrorCount(errors))
		if empty > 0 {
			parts = append(parts, fmt.Sprintf("empty: %d", empty))
		}
		fmt.Println("  " + strings.Join(parts, " | "))
	})
}

// DirtyFileInfo is a simple struct for passing to Printer.
type DirtyFileInfo struct {
	Path     string
	Staged   bool
	Unstaged bool
}

// Summary prints the final summary block.
func (p *Printer) Summary(total, cloned, updated, dirty, branchDrift, unknown, excluded, errors, empty, workspaces int) {
	p.withProgressSuspended(func() {
		fmt.Println()
		fmt.Println(p.colorize(bold, "Summary:"))

		parts := []string{
			fmt.Sprintf("total: %d", total),
		}

		if cloned > 0 {
			parts = append(parts, p.colorize(green, fmt.Sprintf("cloned: %d", cloned)))
		} else {
			parts = append(parts, fmt.Sprintf("cloned: %d", cloned))
		}
		if updated > 0 {
			parts = append(parts, p.colorize(green, fmt.Sprintf("updated: %d", updated)))
		} else {
			parts = append(parts, fmt.Sprintf("updated: %d", updated))
		}
		if dirty > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("dirty: %d", dirty)))
		} else {
			parts = append(parts, fmt.Sprintf("dirty: %d", dirty))
		}
		if branchDrift > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("branch-drift: %d", branchDrift)))
		} else {
			parts = append(parts, fmt.Sprintf("branch-drift: %d", branchDrift))
		}
		if unknown > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("unknown: %d", unknown)))
		} else {
			parts = append(parts, fmt.Sprintf("unknown: %d", unknown))
		}
		if excluded > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("excluded-but-present: %d", excluded)))
		} else {
			parts = append(parts, fmt.Sprintf("excluded-but-present: %d", excluded))
		}
		if errors > 0 {
			parts = append(parts, p.colorize(red, fmt.Sprintf("errors: %d", errors)))
		} else {
			parts = append(parts, fmt.Sprintf("errors: %d", errors))
		}
		if workspaces > 0 {
			parts = append(parts, p.colorize(cyan, fmt.Sprintf("workspaces: %d", workspaces)))
		}
		if empty > 0 {
			parts = append(parts, p.colorize(yellow, fmt.Sprintf("empty: %d", empty)))
		}

		fmt.Println("  " + strings.Join(parts, " | "))
	})
}

// ConfigError prints a configuration error message.
func (p *Printer) ConfigError(err error) {
	p.withProgressSuspended(func() {
		fmt.Printf("%s %s\n",
			p.colorize(red, "config error:"),
			err.Error())
	})
}

// MissingDotfile prints the message when .ghorgsync is not found.
func (p *Printer) MissingDotfile(filename string) {
	p.withProgressSuspended(func() {
		fmt.Printf("No %s configuration file found in current directory. Nothing to do.\n", filename)
	})
}

// AuthError prints an authentication error message.
func (p *Printer) AuthError(err error) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n",
			p.colorize(red, "system"),
			p.colorize(bold, "authentication"),
			p.colorize(red, err.Error()))
	})
}

// AuthSwitched reports an actual change to the active GitHub CLI account.
func (p *Printer) AuthSwitched(user string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s auth %s %s\n", p.colorize(cyan, "system"), p.colorize(green, "[switched]"), user)
	})
}

// ExcludedReason explains why a local repository is excluded from syncing.
func (p *Printer) ExcludedReason(name, reason string) {
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n", p.colorize(cyan, "repo"), p.colorize(bold, name), p.colorize(yellow, "[excluded: "+reason+"; local folder retained]"))
	})
}

// ArchivedStatus reports the outcome of an archived clone inspection or deletion.
func (p *Printer) ArchivedStatus(name, detail string, deleted bool) {
	color := yellow
	if deleted {
		color = green
	}
	p.withProgressSuspended(func() {
		fmt.Printf("  %s %s %s\n", p.colorize(cyan, "repo"), p.colorize(bold, name), p.colorize(color, "[archived: "+detail+"]"))
	})
}

// ArchivedTotals summarizes only the explicit archived deletion phase.
func (p *Printer) ArchivedTotals(deleted, planned, retained int) {
	p.withProgressSuspended(func() {
		fmt.Println(p.colorize(gray, fmt.Sprintf("  archived folders: deleted: %d | would-delete: %d | retained: %d", deleted, planned, retained)))
	})
}

func (p *Printer) colorizeErrorCount(count int) string {
	text := fmt.Sprintf("errors: %d", count)
	if count > 0 {
		return p.colorize(red, text)
	}
	return text
}
