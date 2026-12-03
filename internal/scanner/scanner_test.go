package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/UnitVectorY-Labs/ghorgsync/internal/config"
	"github.com/UnitVectorY-Labs/ghorgsync/internal/model"
)

// makeDotGit creates a .git subdirectory inside dir/repoName to simulate a valid git repo.
func makeDotGit(t *testing.T, dir, repoName string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, repoName, ".git"), 0o755); err != nil {
		t.Fatalf("failed to create .git dir: %v", err)
	}
}

// TestScanDirectory_DotPrefixRepoManaged verifies that a repo whose name starts with a dot
// (e.g. ".github") is recognised as managed when it exists locally as a valid git clone,
// and is NOT added to ManagedMissing (which would trigger an erroneous clone attempt).
func TestScanDirectory_DotPrefixRepoManaged(t *testing.T) {
	dir := t.TempDir()
	makeDotGit(t, dir, ".github")

	repos := []model.RepoInfo{{Name: ".github"}}
	cfg := &config.Config{}

	result, err := ScanDirectory(dir, repos, nil, cfg)
	if err != nil {
		t.Fatalf("ScanDirectory returned error: %v", err)
	}

	if len(result.ManagedMissing) != 0 {
		t.Errorf("expected ManagedMissing to be empty, got %v", result.ManagedMissing)
	}
	if len(result.ManagedFound) != 1 || result.ManagedFound[0] != ".github" {
		t.Errorf("expected ManagedFound=[.github], got %v", result.ManagedFound)
	}
}

// TestScanDirectory_DotPrefixRepoMissing verifies that a repo whose name starts with a dot
// is correctly added to ManagedMissing when it does not yet exist locally.
func TestScanDirectory_DotPrefixRepoMissing(t *testing.T) {
	dir := t.TempDir()
	// deliberately do NOT create .github directory

	repos := []model.RepoInfo{{Name: ".github"}}
	cfg := &config.Config{}

	result, err := ScanDirectory(dir, repos, nil, cfg)
	if err != nil {
		t.Fatalf("ScanDirectory returned error: %v", err)
	}

	if len(result.ManagedFound) != 0 {
		t.Errorf("expected ManagedFound to be empty, got %v", result.ManagedFound)
	}
	if len(result.ManagedMissing) != 1 || result.ManagedMissing[0] != ".github" {
		t.Errorf("expected ManagedMissing=[.github], got %v", result.ManagedMissing)
	}
}

// TestScanDirectory_NonManagedDotDirIgnored verifies that hidden directories that are NOT
// managed repos (e.g. ".git", ".DS_Store") are still ignored and do not appear as Unknown.
func TestScanDirectory_NonManagedDotDirIgnored(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatalf("failed to create .git dir: %v", err)
	}

	cfg := &config.Config{}

	result, err := ScanDirectory(dir, nil, nil, cfg)
	if err != nil {
		t.Fatalf("ScanDirectory returned error: %v", err)
	}

	if len(result.Unknown) != 0 {
		t.Errorf("expected Unknown to be empty (hidden non-managed dirs ignored), got %v", result.Unknown)
	}
}

func TestScanDirectory_UnmanagedGitRepoIsCollision(t *testing.T) {
	dir := t.TempDir()
	makeDotGit(t, dir, "unrelated")
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0755); err != nil {
		t.Fatal(err)
	}
	result, err := ScanDirectory(dir, nil, nil, &config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Collisions) != 1 || result.Collisions[0].Name != "unrelated" {
		t.Fatalf("unexpected collisions: %v", result.Collisions)
	}
	if len(result.Unknown) != 1 || result.Unknown[0].Name != "notes" {
		t.Fatalf("unexpected unknowns: %v", result.Unknown)
	}
	if len(result.ManagedFound) != 0 || len(result.ManagedMissing) != 0 {
		t.Fatal("unrelated repo scheduled for sync")
	}
}

func TestScanDirectory_ExcludedGitRepoIsRetained(t *testing.T) {
	dir := t.TempDir()
	makeDotGit(t, dir, "archived")
	result, err := ScanDirectory(dir, nil, []string{"archived"}, &config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Collisions) != 0 || len(result.ExcludedButPresent) != 1 {
		t.Fatalf("unexpected classification: %+v", result)
	}
}

// makeLinkedWorktree creates a simulated git linked worktree at wtDir linked to
// parentDir/.git/worktrees/wtID, using either absolute or relative gitdir paths.
func makeLinkedWorktree(t *testing.T, parentDir, wtDir, wtID string, relative bool) {
	t.Helper()
	adminDir := filepath.Join(parentDir, ".git", "worktrees", wtID)
	if err := os.MkdirAll(adminDir, 0o755); err != nil {
		t.Fatalf("failed to create worktree admin dir: %v", err)
	}
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatalf("failed to create worktree dir: %v", err)
	}
	wtDotGit := filepath.Join(wtDir, ".git")

	gitdirTarget := adminDir
	backTarget := wtDotGit
	if relative {
		var err error
		gitdirTarget, err = filepath.Rel(wtDir, adminDir)
		if err != nil {
			t.Fatalf("failed to compute relative gitdir: %v", err)
		}
		backTarget, err = filepath.Rel(adminDir, wtDotGit)
		if err != nil {
			t.Fatalf("failed to compute relative back-pointer: %v", err)
		}
	}

	if err := os.WriteFile(wtDotGit, []byte("gitdir: "+gitdirTarget+"\n"), 0o644); err != nil {
		t.Fatalf("failed to write worktree .git file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(adminDir, "gitdir"), []byte(backTarget+"\n"), 0o644); err != nil {
		t.Fatalf("failed to write worktree admin gitdir: %v", err)
	}
}

func TestScanDirectory_LinkedWorktreeOfManagedRepoIsWorkspace(t *testing.T) {
	for _, relative := range []bool{false, true} {
		name := "absolute"
		if relative {
			name = "relative"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			makeDotGit(t, dir, "zzz-repo")
			// Name worktree so it sorts alphabetically before its parent repo.
			makeLinkedWorktree(t, filepath.Join(dir, "zzz-repo"), filepath.Join(dir, "aaa-workspace"), "aaa-workspace", relative)

			repos := []model.RepoInfo{{Name: "zzz-repo"}}
			result, err := ScanDirectory(dir, repos, nil, &config.Config{})
			if err != nil {
				t.Fatalf("ScanDirectory returned error: %v", err)
			}
			if len(result.Collisions) != 0 {
				t.Errorf("expected no collisions, got %+v", result.Collisions)
			}
			if len(result.Unknown) != 0 {
				t.Errorf("expected no unknown folders, got %+v", result.Unknown)
			}
			if len(result.ManagedFound) != 1 || result.ManagedFound[0] != "zzz-repo" {
				t.Errorf("expected ManagedFound=[zzz-repo], got %v", result.ManagedFound)
			}
			if len(result.Workspaces) != 1 {
				t.Fatalf("expected 1 workspace, got %+v", result.Workspaces)
			}
			ws := result.Workspaces[0]
			if ws.Name != "aaa-workspace" || ws.Classification != model.ClassWorkspace || ws.Detail != "zzz-repo" {
				t.Errorf("unexpected workspace entry: %+v", ws)
			}
		})
	}
}

func TestScanDirectory_LinkedWorktreeOfExternalRepoIsCollision(t *testing.T) {
	syncRoot := t.TempDir()
	otherRoot := t.TempDir()

	makeDotGit(t, syncRoot, "my-repo")
	makeDotGit(t, otherRoot, "external-repo")
	makeLinkedWorktree(t, filepath.Join(otherRoot, "external-repo"), filepath.Join(syncRoot, "external-wt"), "external-wt", false)

	repos := []model.RepoInfo{{Name: "my-repo"}}
	result, err := ScanDirectory(syncRoot, repos, nil, &config.Config{})
	if err != nil {
		t.Fatalf("ScanDirectory returned error: %v", err)
	}
	if len(result.Workspaces) != 0 {
		t.Errorf("expected no workspaces, got %+v", result.Workspaces)
	}
	if len(result.Collisions) != 1 || result.Collisions[0].Name != "external-wt" {
		t.Errorf("expected collision for external-wt, got %+v", result.Collisions)
	}
}

func TestScanDirectory_LinkedWorktreeOfUnmanagedOrExcludedRepoIsCollision(t *testing.T) {
	dir := t.TempDir()
	makeDotGit(t, dir, "managed-repo")
	makeDotGit(t, dir, "unrelated-repo")
	makeDotGit(t, dir, "excluded-repo")

	makeLinkedWorktree(t, filepath.Join(dir, "unrelated-repo"), filepath.Join(dir, "unrelated-wt"), "unrelated-wt", false)
	makeLinkedWorktree(t, filepath.Join(dir, "excluded-repo"), filepath.Join(dir, "excluded-wt"), "excluded-wt", false)

	repos := []model.RepoInfo{{Name: "managed-repo"}}
	result, err := ScanDirectory(dir, repos, []string{"excluded-repo"}, &config.Config{})
	if err != nil {
		t.Fatalf("ScanDirectory returned error: %v", err)
	}
	if len(result.Workspaces) != 0 {
		t.Errorf("expected no workspaces, got %+v", result.Workspaces)
	}
	// Collisions should include unrelated-repo, unrelated-wt, and excluded-wt.
	collisionNames := make(map[string]bool)
	for _, c := range result.Collisions {
		collisionNames[c.Name] = true
	}
	for _, want := range []string{"unrelated-repo", "unrelated-wt", "excluded-wt"} {
		if !collisionNames[want] {
			t.Errorf("expected collision for %q, got %+v", want, result.Collisions)
		}
	}
}

func TestScanDirectory_InvalidOrSpoofedWorktreeIsCollision(t *testing.T) {
	dir := t.TempDir()
	makeDotGit(t, dir, "my-repo")

	// 1. Spoofed .git file pointing to a real worktree admin dir whose back-pointer points elsewhere.
	makeLinkedWorktree(t, filepath.Join(dir, "my-repo"), filepath.Join(dir, "real-wt"), "real-wt", false)
	spoofDir := filepath.Join(dir, "spoof-wt")
	if err := os.MkdirAll(spoofDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spoofDir, ".git"), []byte("gitdir: "+filepath.Join(dir, "my-repo", ".git", "worktrees", "real-wt")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Stale worktree pointing to a missing admin directory.
	staleDir := filepath.Join(dir, "stale-wt")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, ".git"), []byte("gitdir: "+filepath.Join(dir, "my-repo", ".git", "worktrees", "gone")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Submodule-style .git file pointing into .git/modules/sub.
	subAdminDir := filepath.Join(dir, "my-repo", ".git", "modules", "sub")
	if err := os.MkdirAll(subAdminDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(dir, "sub-dir")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, ".git"), []byte("gitdir: "+subAdminDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Worktree occupying the name of another managed repository.
	makeLinkedWorktree(t, filepath.Join(dir, "my-repo"), filepath.Join(dir, "other-repo"), "other-repo", false)

	repos := []model.RepoInfo{{Name: "my-repo"}, {Name: "other-repo"}}
	result, err := ScanDirectory(dir, repos, nil, &config.Config{})
	if err != nil {
		t.Fatalf("ScanDirectory returned error: %v", err)
	}
	if len(result.Workspaces) != 1 || result.Workspaces[0].Name != "real-wt" {
		t.Fatalf("expected only real-wt as workspace, got %+v", result.Workspaces)
	}
	collisionNames := make(map[string]bool)
	for _, c := range result.Collisions {
		collisionNames[c.Name] = true
	}
	for _, want := range []string{"spoof-wt", "stale-wt", "sub-dir", "other-repo"} {
		if !collisionNames[want] {
			t.Errorf("expected collision for %q, got %+v", want, result.Collisions)
		}
	}
}
