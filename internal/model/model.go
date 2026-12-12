package model

// RepoInfo represents a GitHub repository from the org inventory.
// IsPrivate includes both private and internal visibility.
type RepoInfo struct {
	Name          string
	CloneURL      string
	DefaultBranch string
	IsPrivate     bool
	IsArchived    bool
	IsEmpty       bool // true when the repository has no commits (never pushed to)
}

// LocalClassification represents the classification of a local directory entry.
type LocalClassification int

const (
	ClassManaged            LocalClassification = iota // Matches an included repo
	ClassUnknown                                       // No matching repo (included or excluded)
	ClassExcludedButPresent                            // Matches an excluded repo name/pattern
	ClassCollision                                     // Path exists but is not a valid clone
	ClassWorkspace                                     // Linked git worktree of a managed repo in the same folder
)

// String returns a human-readable name for the classification.
func (c LocalClassification) String() string {
	switch c {
	case ClassManaged:
		return "managed"
	case ClassUnknown:
		return "unknown"
	case ClassExcludedButPresent:
		return "excluded-but-present"
	case ClassCollision:
		return "collision"
	case ClassWorkspace:
		return "workspace"
	default:
		return "unknown"
	}
}

// RepoAction represents the action taken or finding for a repository.
type RepoAction int

const (
	ActionNone           RepoAction = iota
	ActionCloned                    // Repository was cloned
	ActionUpdated                   // Repository was pulled with new changes
	ActionAlreadyCurrent            // Repository was already up to date
	ActionDirty                     // Repository has uncommitted changes
	ActionBranchDrift               // Repository was on wrong branch (checkout performed)
	ActionCloneError                // Clone failed
	ActionFetchError                // Fetch failed
	ActionCheckoutError             // Checkout failed
	ActionPullError                 // Pull failed
	ActionReset                     // Diverged default branch was reset to origin
	ActionResetPlanned              // Diverged default branch would be reset (dry-run)
	ActionResetError                // Reset of diverged default branch failed
	ActionSubmoduleError            // Submodule update failed
	ActionIdentityError             // Origin does not match GitHub metadata
)

// String returns a human-readable name for the action.
func (a RepoAction) String() string {
	switch a {
	case ActionNone:
		return "none"
	case ActionCloned:
		return "cloned"
	case ActionUpdated:
		return "updated"
	case ActionAlreadyCurrent:
		return "up-to-date"
	case ActionDirty:
		return "dirty"
	case ActionBranchDrift:
		return "branch-drift"
	case ActionCloneError:
		return "clone-error"
	case ActionFetchError:
		return "fetch-error"
	case ActionCheckoutError:
		return "checkout-error"
	case ActionPullError:
		return "pull-error"
	case ActionReset:
		return "reset"
	case ActionResetPlanned:
		return "would-reset"
	case ActionResetError:
		return "reset-error"
	case ActionIdentityError:
		return "identity-error"
	case ActionSubmoduleError:
		return "submodule-error"
	default:
		return "unknown"
	}
}

// DirtyFile represents a single changed file in a dirty repo.
type DirtyFile struct {
	Path     string
	Staged   bool
	Unstaged bool
}

// RepoResult holds the outcome of processing a single repository.
type RepoResult struct {
	Name          string
	Action        RepoAction
	CurrentBranch string
	DefaultBranch string
	Error         error
	DirtyFiles    []DirtyFile
	Additions     int
	Deletions     int
	BranchDrift   bool   // true if current != default branch at start
	Updated       bool   // true if pull or reset brought new changes
	ResetFrom     string // short SHA of local HEAD before reset
	ResetTo       string // short SHA of origin/<default> target
	Ahead         int    // commits local HEAD is ahead of origin/<default>
	Behind        int    // commits local HEAD is behind origin/<default>
	StatusOutput  string // colorized git status --short output (used by --status mode)
}

// LocalEntry represents a classified local directory entry.
type LocalEntry struct {
	Name           string
	Classification LocalClassification
	Detail         string // additional info (e.g., collision reason)
}

// Summary holds aggregate counts for the final report.
type Summary struct {
	TotalRepos         int
	Cloned             int
	Updated            int
	Dirty              int
	BranchDrift        int
	UnknownFolders     int
	ExcludedButPresent int
	Workspaces         int
	Errors             int
	Empty              int // repositories that exist on GitHub but have no commits
}
