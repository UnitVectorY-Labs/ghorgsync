package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/UnitVectorY-Labs/ghorgsync/internal/config"
	"github.com/UnitVectorY-Labs/ghorgsync/internal/model"
)

const maxGitFileSize = 4096

// ScanResult holds the result of scanning the local directory.
type ScanResult struct {
	// ManagedFound are repos that exist locally and match an included repo
	ManagedFound []string
	// ManagedMissing are repos that don't exist locally (clone candidates)
	ManagedMissing []string
	// Collisions are repos where the path exists but isn't a valid git clone
	Collisions []model.LocalEntry
	// Unknown are directories that don't match any repo (included or excluded)
	Unknown []model.LocalEntry
	// ExcludedButPresent are directories matching excluded repos
	ExcludedButPresent []model.LocalEntry
	// Workspaces are linked git worktrees belonging to a managed repo in this folder
	Workspaces []model.LocalEntry
}

// ScanDirectory scans the given directory and classifies each immediate child entry.
// includedRepos: repos after visibility+exclusion filtering (the ones we want to manage)
// excludedNames: repo names that were excluded by config
// allRepoNames: set of all org repo names (before exclusion) for unknown classification
func ScanDirectory(dir string, includedRepos []model.RepoInfo, excludedNames []string, cfg *config.Config) (*ScanResult, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading directory: %w", err)
	}

	// Build lookup maps
	includedMap := make(map[string]model.RepoInfo)
	for _, r := range includedRepos {
		includedMap[r.Name] = r
	}
	excludedSet := make(map[string]bool)
	for _, name := range excludedNames {
		excludedSet[name] = true
	}

	result := &ScanResult{}
	localDirs := make(map[string]bool)
	managedFoundSet := make(map[string]bool)
	var unmatchedDirs []string

	// Pass 1: classify managed and excluded entries so managedFoundSet is complete
	// before inspecting candidate linked worktrees (independent of entry sort order).
	for _, entry := range entries {
		name := entry.Name()
		// Skip hidden files/directories (starting with .) unless they are a managed repo
		if len(name) > 0 && name[0] == '.' {
			if _, ok := includedMap[name]; !ok {
				continue
			}
		}
		// Only consider directories
		if !entry.IsDir() {
			// If a regular file matches a managed repo name, it's a collision
			if _, ok := includedMap[name]; ok {
				result.Collisions = append(result.Collisions, model.LocalEntry{
					Name:           name,
					Classification: model.ClassCollision,
					Detail:         "path is a file, not a directory",
				})
			}
			continue
		}

		localDirs[name] = true

		if _, ok := includedMap[name]; ok {
			// Check if it's a valid git repo
			gitDir := filepath.Join(dir, name, ".git")
			info, err := os.Stat(gitDir)
			if err != nil || !info.IsDir() {
				result.Collisions = append(result.Collisions, model.LocalEntry{
					Name:           name,
					Classification: model.ClassCollision,
					Detail:         "directory exists but is not a git repository",
				})
				continue
			}
			result.ManagedFound = append(result.ManagedFound, name)
			managedFoundSet[name] = true
		} else if excludedSet[name] || cfg.IsExcluded(name) {
			result.ExcludedButPresent = append(result.ExcludedButPresent, model.LocalEntry{
				Name:           name,
				Classification: model.ClassExcludedButPresent,
			})
		} else {
			unmatchedDirs = append(unmatchedDirs, name)
		}
	}

	// Pass 2: classify remaining directories as workspaces, collisions, or unknown folders.
	for _, name := range unmatchedDirs {
		if parentRepo, ok := detectLinkedWorktree(dir, name, managedFoundSet); ok {
			result.Workspaces = append(result.Workspaces, model.LocalEntry{
				Name:           name,
				Classification: model.ClassWorkspace,
				Detail:         parentRepo,
			})
		} else if _, err := os.Lstat(filepath.Join(dir, name, ".git")); err == nil {
			result.Collisions = append(result.Collisions, model.LocalEntry{
				Name: name, Classification: model.ClassCollision,
				Detail: "local git repository is not included in GitHub discovery; left untouched",
			})
		} else {
			result.Unknown = append(result.Unknown, model.LocalEntry{
				Name:           name,
				Classification: model.ClassUnknown,
			})
		}
	}

	// Determine missing repos (included but not found locally)
	for _, r := range includedRepos {
		if !localDirs[r.Name] {
			// Also check it's not a collision (file at path)
			isCollision := false
			for _, c := range result.Collisions {
				if c.Name == r.Name {
					isCollision = true
					break
				}
			}
			if !isCollision {
				result.ManagedMissing = append(result.ManagedMissing, r.Name)
			}
		}
	}

	return result, nil
}

// detectLinkedWorktree checks whether rootDir/entryName is a linked git worktree
// belonging to a managed repository in rootDir. If valid, it returns the parent
// repository name and true.
func detectLinkedWorktree(rootDir, entryName string, managedRepos map[string]bool) (string, bool) {
	if len(managedRepos) == 0 {
		return "", false
	}

	entryDir := filepath.Join(rootDir, entryName)
	dotGitPath := filepath.Join(entryDir, ".git")
	info, err := os.Lstat(dotGitPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxGitFileSize {
		return "", false
	}

	raw, err := os.ReadFile(dotGitPath)
	if err != nil {
		return "", false
	}
	line := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(line, "gitdir:") {
		return "", false
	}
	target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if target == "" || strings.ContainsAny(target, "\r\n") {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(entryDir, target)
	}
	target = filepath.Clean(target)

	targetInfo, err := os.Stat(target)
	if err != nil || !targetInfo.IsDir() {
		return "", false
	}

	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return "", false
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", false
	}
	realDotGit, err := filepath.EvalSymlinks(dotGitPath)
	if err != nil {
		return "", false
	}

	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 4 || parts[1] != ".git" || parts[2] != "worktrees" || parts[3] == "" || parts[3] == "." || parts[3] == ".." {
		return "", false
	}

	parentRepo := parts[0]
	if !managedRepos[parentRepo] {
		return "", false
	}

	// Verify the parent repository's worktree metadata points back to this worktree's .git file.
	backPtrPath := filepath.Join(realTarget, "gitdir")
	backInfo, err := os.Lstat(backPtrPath)
	if err != nil || !backInfo.Mode().IsRegular() || backInfo.Size() > maxGitFileSize {
		return "", false
	}
	backRaw, err := os.ReadFile(backPtrPath)
	if err != nil {
		return "", false
	}
	backTarget := strings.TrimSpace(string(backRaw))
	if backTarget == "" || strings.ContainsAny(backTarget, "\r\n") {
		return "", false
	}
	if !filepath.IsAbs(backTarget) {
		backTarget = filepath.Join(realTarget, backTarget)
	}
	realBackTarget, err := filepath.EvalSymlinks(filepath.Clean(backTarget))
	if err != nil || realBackTarget != realDotGit {
		return "", false
	}

	return parentRepo, true
}
