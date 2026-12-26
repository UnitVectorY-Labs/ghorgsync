package sync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/UnitVectorY-Labs/ghorgsync/internal/model"
)

// mockGitRunner is a test double for GitRunner.
type mockGitRunner struct {
	currentBranch       string
	branchErr           error
	dirty               bool
	dirtyFiles          []model.DirtyFile
	dirtyErr            error
	diffStatsErr        error
	statusOutput        string
	statusErr           error
	remoteURL           string
	pullChanged         bool
	pullErr             error
	ahead               int
	behind              int
	aheadBehindErr      error
	aheadBehindCalled   bool
	shortRevs           map[string]string
	shortRevErr         error
	resetErr            error
	resetCalled         bool
	resetRef            string
	submoduleUpdateCall int
	submoduleErrOnCall  int
	submoduleErr        error
}

func (m *mockGitRunner) Clone(url, dest string) error { return nil }
func (m *mockGitRunner) Fetch(repoDir string) error   { return nil }
func (m *mockGitRunner) SubmoduleUpdate(repoDir string) error {
	m.submoduleUpdateCall++
	if m.submoduleErr != nil && (m.submoduleErrOnCall == 0 || m.submoduleUpdateCall == m.submoduleErrOnCall) {
		return m.submoduleErr
	}
	return nil
}
func (m *mockGitRunner) Checkout(repoDir, branch string) error { return nil }
func (m *mockGitRunner) PullFF(repoDir string) (bool, error)   { return m.pullChanged, m.pullErr }
func (m *mockGitRunner) AheadBehind(repoDir, remoteRef string) (int, int, error) {
	m.aheadBehindCalled = true
	return m.ahead, m.behind, m.aheadBehindErr
}
func (m *mockGitRunner) ShortRev(repoDir, rev string) (string, error) {
	if m.shortRevErr != nil {
		return "", m.shortRevErr
	}
	if m.shortRevs != nil {
		return m.shortRevs[rev], nil
	}
	return "", nil
}
func (m *mockGitRunner) ResetHard(repoDir, remoteRef string) error {
	m.resetCalled = true
	m.resetRef = remoteRef
	return m.resetErr
}
func (m *mockGitRunner) RemoteURL(repoDir string) (string, error) {
	if m.remoteURL != "" {
		return m.remoteURL, nil
	}
	return "https://github.com/acme/test-repo.git", nil
}
func (m *mockGitRunner) DiffStats(repoDir string) (int, int, error) { return 0, 0, m.diffStatsErr }
func (m *mockGitRunner) CurrentBranch(repoDir string) (string, error) {
	return m.currentBranch, m.branchErr
}
func (m *mockGitRunner) IsDirty(repoDir string) (bool, []model.DirtyFile, error) {
	return m.dirty, m.dirtyFiles, m.dirtyErr
}
func (m *mockGitRunner) StatusShort(repoDir string) (string, error) {
	return m.statusOutput, m.statusErr
}
func (m *mockGitRunner) IgnoredPaths(repoDir string) ([]string, error) { return nil, nil }

func TestStatusRepo_CleanOnDefaultBranch(t *testing.T) {
	eng := &Engine{
		Git:     &mockGitRunner{currentBranch: "main"},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)

	if result.Action != model.ActionAlreadyCurrent {
		t.Errorf("expected ActionAlreadyCurrent, got %v", result.Action)
	}
}

func TestStatusRepo_DirtyRepo(t *testing.T) {
	eng := &Engine{
		Git: &mockGitRunner{
			currentBranch: "main",
			dirty:         true,
			dirtyFiles:    []model.DirtyFile{{Path: "file.go", Unstaged: true}},
			statusOutput:  " M file.go\n",
		},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)

	if result.Action != model.ActionDirty {
		t.Errorf("expected ActionDirty, got %v", result.Action)
	}
	if result.StatusOutput != " M file.go\n" {
		t.Errorf("expected status output, got %q", result.StatusOutput)
	}
	if len(result.DirtyFiles) != 1 {
		t.Errorf("expected 1 dirty file, got %d", len(result.DirtyFiles))
	}
}

func TestStatusRepo_BranchDrift(t *testing.T) {
	eng := &Engine{
		Git:     &mockGitRunner{currentBranch: "feature"},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)

	if result.Action != model.ActionBranchDrift {
		t.Errorf("expected ActionBranchDrift, got %v", result.Action)
	}
	if result.CurrentBranch != "feature" {
		t.Errorf("expected current branch 'feature', got %q", result.CurrentBranch)
	}
}

func TestStatusRepo_DirtyWithBranchDrift(t *testing.T) {
	eng := &Engine{
		Git: &mockGitRunner{
			currentBranch: "feature",
			dirty:         true,
			dirtyFiles:    []model.DirtyFile{{Path: "file.go", Staged: true}},
			statusOutput:  "M  file.go\n",
		},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)

	// Dirty takes precedence over branch drift
	if result.Action != model.ActionDirty {
		t.Errorf("expected ActionDirty, got %v", result.Action)
	}
	if !result.BranchDrift {
		t.Error("expected BranchDrift to be true")
	}
}

func TestStatusRepo_BranchError(t *testing.T) {
	eng := &Engine{
		Git:     &mockGitRunner{branchErr: errors.New("not a git repo")},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)

	if result.Action != model.ActionFetchError {
		t.Errorf("expected ActionFetchError, got %v", result.Action)
	}
	if result.Error == nil {
		t.Error("expected error to be set")
	}
}

func TestStatusRepo_DirtyCheckError(t *testing.T) {
	eng := &Engine{
		Git: &mockGitRunner{
			currentBranch: "main",
			dirtyErr:      errors.New("status failed"),
		},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)

	if result.Action != model.ActionFetchError {
		t.Errorf("expected ActionFetchError, got %v", result.Action)
	}
}

func TestProcessRepo_DivergedDefaultModeReturnsPullError(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp"}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionPullError {
		t.Fatalf("expected ActionPullError, got %v", result.Action)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must not be called without ResetDiverged")
	}
}

func TestProcessRepo_ResetDivergedResetsCleanRepo(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        2,
		shortRevs:     map[string]string{"HEAD": "dd1a36a", "origin/main": "ede04b6"},
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionReset {
		t.Fatalf("expected ActionReset, got %v (err=%v)", result.Action, result.Error)
	}
	if !mock.resetCalled || mock.resetRef != "origin/main" {
		t.Fatalf("expected ResetHard(origin/main), called=%v ref=%q", mock.resetCalled, mock.resetRef)
	}
	if !result.Updated {
		t.Error("expected Updated=true")
	}
	if result.ResetFrom != "dd1a36a" || result.ResetTo != "ede04b6" {
		t.Errorf("unexpected revs: %q -> %q", result.ResetFrom, result.ResetTo)
	}
	if result.Ahead != 1 || result.Behind != 2 {
		t.Errorf("unexpected counts: ahead=%d behind=%d", result.Ahead, result.Behind)
	}
	if mock.submoduleUpdateCall != 2 {
		t.Errorf("expected 2 submodule updates (pre-check and post-reset), got %d", mock.submoduleUpdateCall)
	}
}

func TestProcessRepo_ResetDivergedDryRunPreviewsWithoutReset(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
		shortRevs:     map[string]string{"HEAD": "dd1a36a", "origin/main": "ede04b6"},
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true, DryRun: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionResetPlanned {
		t.Fatalf("expected ActionResetPlanned, got %v", result.Action)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must not be called during dry-run")
	}
	if result.Updated {
		t.Error("expected Updated=false during dry-run")
	}
	if result.Error != nil {
		t.Errorf("expected nil error during dry-run, got %v", result.Error)
	}
}

func TestProcessRepo_ResetDivergedProtectsDirtyRepo(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch: "main",
		dirty:         true,
		dirtyFiles:    []model.DirtyFile{{Path: "file.txt", Unstaged: true}},
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionDirty {
		t.Fatalf("expected ActionDirty, got %v", result.Action)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must never be called on dirty repo")
	}
}

func TestProcessRepo_ResetDivergedPreservesLocalAheadOnly(t *testing.T) {
	// Purely ahead local branch (ahead > 0, behind == 0) must never be reset.
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       errors.New("some pull error"),
		ahead:         2,
		behind:        0,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionPullError {
		t.Fatalf("expected ActionPullError for non-diverged ahead-only branch, got %v", result.Action)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must not be called when behind == 0")
	}
}

func TestProcessRepo_ResetDivergedNonDivergencePullErrorStaysPullError(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch:  "main",
		pullErr:        errors.New("network failure"),
		aheadBehindErr: errors.New("unknown revision origin/main"),
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionPullError {
		t.Fatalf("expected ActionPullError, got %v", result.Action)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must not be called when AheadBehind fails")
	}
}

func TestProcessRepo_ResetDivergedWithBranchDrift(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch: "feature",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
		shortRevs:     map[string]string{"HEAD": "aaa1111", "origin/main": "bbb2222"},
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionReset {
		t.Fatalf("expected ActionReset, got %v", result.Action)
	}
	if !result.BranchDrift {
		t.Error("expected BranchDrift=true")
	}
	if result.CurrentBranch != "main" {
		t.Errorf("expected CurrentBranch=main, got %q", result.CurrentBranch)
	}
}

func TestProcessRepo_ResetDivergedResetError(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
		resetErr:      errors.New("index locked"),
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionResetError {
		t.Fatalf("expected ActionResetError, got %v", result.Action)
	}
	if result.Error == nil {
		t.Error("expected error to be set")
	}
}

func TestProcessRepo_ResetDivergedSubmoduleErrorAfterReset(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch:      "main",
		pullErr:            errors.New("not possible to fast-forward"),
		ahead:              1,
		behind:             1,
		submoduleErrOnCall: 2,
		submoduleErr:       errors.New("submodule unreachable"),
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionSubmoduleError {
		t.Fatalf("expected ActionSubmoduleError, got %v", result.Action)
	}
	if !result.Updated {
		t.Error("expected Updated=true since reset completed before submodule failure")
	}
}

func TestProcessRepo_ResetDivergedRespectsIdentityGate(t *testing.T) {
	mock := &mockGitRunner{
		remoteURL:     "https://github.com/other/test-repo.git",
		currentBranch: "main",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)

	if result.Action != model.ActionIdentityError {
		t.Fatalf("expected ActionIdentityError, got %v", result.Action)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must never be called on identity mismatch")
	}
}

func TestProcessRepo_InterruptedDiffStatsNotSwallowed(t *testing.T) {
	timeoutErr := &GitIdleTimeoutError{Operation: "diff", Limit: time.Minute}
	eng := &Engine{
		Git: &mockGitRunner{
			currentBranch: "main",
			dirty:         true,
			dirtyFiles:    []model.DirtyFile{{Path: "file.go", Unstaged: true}},
			diffStatsErr:  timeoutErr,
		},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)
	if result.Action != model.ActionFetchError || !errors.Is(result.Error, timeoutErr) {
		t.Fatalf("expected ActionFetchError with timeout, got action=%v err=%v", result.Action, result.Error)
	}
}

func TestStatusRepo_InterruptedStatusShortNotSwallowed(t *testing.T) {
	eng := &Engine{
		Git: &mockGitRunner{
			currentBranch: "main",
			dirty:         true,
			dirtyFiles:    []model.DirtyFile{{Path: "file.go", Unstaged: true}},
			statusErr:     context.Canceled,
		},
		BaseDir: "/tmp",
	}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.StatusRepo(repo)
	if result.Action != model.ActionFetchError || !errors.Is(result.Error, context.Canceled) {
		t.Fatalf("expected ActionFetchError with context.Canceled, got action=%v err=%v", result.Action, result.Error)
	}
}

func TestProcessRepo_ResetDivergedSkipsResetWhenPullInterrupted(t *testing.T) {
	timeoutErr := &GitIdleTimeoutError{Operation: "pull", Limit: 2 * time.Minute}
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       timeoutErr,
		ahead:         1,
		behind:        1,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)
	if result.Action != model.ActionPullError || !errors.Is(result.Error, timeoutErr) {
		t.Fatalf("expected ActionPullError with timeout, got action=%v err=%v", result.Action, result.Error)
	}
	if mock.aheadBehindCalled || mock.resetCalled {
		t.Fatal("divergence inspection and reset must not run after interrupted pull")
	}
}

func TestProcessRepo_ResetDivergedPropagatesAheadBehindInterruption(t *testing.T) {
	mock := &mockGitRunner{
		currentBranch:  "main",
		pullErr:        errors.New("not possible to fast-forward"),
		aheadBehindErr: context.Canceled,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)
	if result.Action != model.ActionResetError || !errors.Is(result.Error, context.Canceled) {
		t.Fatalf("expected ActionResetError with context.Canceled, got action=%v err=%v", result.Action, result.Error)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must not run after interrupted AheadBehind")
	}
}

func TestProcessRepo_ResetDivergedPropagatesShortRevInterruption(t *testing.T) {
	timeoutErr := &GitIdleTimeoutError{Operation: "rev-parse", Limit: time.Minute}
	mock := &mockGitRunner{
		currentBranch: "main",
		pullErr:       errors.New("not possible to fast-forward"),
		ahead:         1,
		behind:        1,
		shortRevErr:   timeoutErr,
	}
	eng := &Engine{Git: mock, BaseDir: "/tmp", ResetDiverged: true}
	repo := model.RepoInfo{Name: "test-repo", DefaultBranch: "main", CloneURL: "https://github.com/acme/test-repo.git"}

	result := eng.ProcessRepo(repo)
	if result.Action != model.ActionResetError || !errors.Is(result.Error, timeoutErr) {
		t.Fatalf("expected ActionResetError with timeout, got action=%v err=%v", result.Action, result.Error)
	}
	if mock.resetCalled {
		t.Fatal("ResetHard must not run after interrupted ShortRev")
	}
}
