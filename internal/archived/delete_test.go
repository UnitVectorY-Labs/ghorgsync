package archived

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/UnitVectorY-Labs/ghorgsync/internal/config"
	"github.com/UnitVectorY-Labs/ghorgsync/internal/model"
	"github.com/UnitVectorY-Labs/ghorgsync/internal/sync"
)

func TestPath(t *testing.T) {
	for _, name := range []string{"", ".", "..", ".hidden", "../repo", "a/b", `a\b`, "/repo"} {
		if _, err := Path("/sync", name); err == nil {
			t.Errorf("accepted unsafe name %q", name)
		}
	}
	if got, err := Path("/sync", "my-repo"); err != nil || got != "/sync/my-repo" {
		t.Fatalf("Path = %q, %v", got, err)
	}
}

func TestMatchRemote(t *testing.T) {
	expected := "https://github.com/Owner/Repo.git"
	for _, remote := range []string{expected, "git@github.com:owner/repo.git", "ssh://git@github.com/OWNER/REPO", "https://github.com/owner/repo"} {
		if !MatchRemote(remote, expected) {
			t.Errorf("rejected matching remote %q", remote)
		}
	}
	for _, remote := range []string{"", "/local/owner/repo", "https://github.com.evil/Owner/Repo.git", "https://github.com/other/Repo.git", "https://github.com/Owner/Repo.git?token=abc", "https://user@github.com/Owner/Repo.git", "https://github.com/Owner/Repo/extra", "git@evil:Owner/Repo.git"} {
		if MatchRemote(remote, expected) {
			t.Errorf("accepted mismatched remote %q", remote)
		}
	}
	if MatchRemote("", "") {
		t.Fatal("empty URLs must not match")
	}
}

func TestValidateContent(t *testing.T) {
	for _, status := range []string{"M  tracked", " M tracked", "?? new", "D  deleted", "UU conflict"} {
		if validateContent(status, "", "") == nil {
			t.Errorf("accepted local content %q", status)
		}
	}
	for _, flags := range []string{"S sparse", "h hidden", "s sparse", "H normal\nh hidden"} {
		if validateContent("", "", flags) == nil {
			t.Errorf("accepted hidden index content %q", flags)
		}
	}
	if validateContent("", "100644 abc 0\tfile\n160000 def 0\tmodule", "") == nil {
		t.Fatal("accepted submodule")
	}
	if err := validateContent("", "100644 abc 0\tfile", "H file"); err != nil {
		t.Fatalf("rejected ordinary clean index: %v", err)
	}
}

func TestCandidate(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name string
		repo model.RepoInfo
		cfg  config.Config
		want bool
	}{
		{"archived public", model.RepoInfo{IsArchived: true}, config.Config{}, true},
		{"archived private", model.RepoInfo{IsArchived: true, IsPrivate: true}, config.Config{}, true},
		{"active", model.RepoInfo{}, config.Config{}, false},
		{"empty", model.RepoInfo{IsArchived: true, IsEmpty: true}, config.Config{}, false},
		{"included archives", model.RepoInfo{IsArchived: true}, config.Config{IncludeArchived: &yes}, false},
		{"public filtered", model.RepoInfo{IsArchived: true}, config.Config{IncludePublic: &no, ExcludeRepos: []string{".*"}}, false},
		{"private filtered", model.RepoInfo{IsArchived: true, IsPrivate: true}, config.Config{IncludePrivate: &no}, false},
		{"also name excluded", model.RepoInfo{IsArchived: true}, config.Config{ExcludeRepos: []string{".*"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Candidate(tt.repo, &tt.cfg); got != tt.want {
				t.Fatalf("Candidate = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProtectedContentReasons(t *testing.T) {
	for _, tt := range []struct{ status, want string }{
		{" M tracked\n!! ignored", "1 changed or untracked entries"},
		{"?? new", "1 changed or untracked entries"},
	} {
		err := validateContent(tt.status, "", "")
		if !IsRetained(err) || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("reason = %v, want %s", err, tt.want)
		}
	}
	if IsRetained(fmt.Errorf("command failed")) || IsRetained(nil) {
		t.Fatal("operational errors must not be safety findings")
	}
	if !IsRetained(fmt.Errorf("wrapped: %w", &RetainedError{Reason: "protected"})) {
		t.Fatal("wrapped finding was lost")
	}
}

func TestIgnoredContentAllowsDeletion(t *testing.T) {
	status := "!! .DS_Store\n!! .vscode/settings.json\n!! target/output.jar"
	if err := validateContent(status, "100644 abc 0\tfile", "H file"); err != nil {
		t.Fatalf("ignored-only content should allow deletion: %v", err)
	}
	for _, protected := range []string{" M tracked", "M  staged", "?? new", "D  deleted", "UU conflict"} {
		if err := validateContent(status+"\n"+protected, "", ""); !IsRetained(err) {
			t.Fatalf("ignored content must not bypass protection for %q: %v", protected, err)
		}
	}
	if err := validateContent(status, "160000 abc 0\tmodule", ""); err == nil {
		t.Fatal("ignored content bypassed submodule protection")
	}
	if err := validateContent(status, "", "h hidden"); err == nil {
		t.Fatal("ignored content bypassed index flag protection")
	}
}

func TestForcePreservesEligibilityAndPathGuards(t *testing.T) {
	root := t.TempDir()
	for _, repo := range []model.RepoInfo{
		{Name: "active"},
		{Name: "../escape", IsArchived: true},
		{Name: ".hidden", IsArchived: true},
		{Name: "missing", IsArchived: true},
	} {
		if _, err := Check(root, repo, true); err == nil {
			t.Fatalf("force bypassed guard for %+v", repo)
		}
	}
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(root, model.RepoInfo{Name: "linked", IsArchived: true}, true); err == nil {
		t.Fatal("force accepted symlink")
	}
	// A .git file indicates a linked worktree, not an eligible standalone clone.
	clone := filepath.Join(root, "worktree")
	if err := os.Mkdir(clone, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, ".git"), []byte("gitdir: elsewhere"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(root, model.RepoInfo{Name: "worktree", IsArchived: true}, true); err == nil {
		t.Fatal("force accepted worktree")
	}
}

func TestCheckRespectsCanceledContext(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "archived-repo", ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Check(root, model.RepoInfo{
		Name:       "archived-repo",
		IsArchived: true,
		CloneURL:   "https://github.com/acme/archived-repo.git",
	}, false, sync.GitOptions{Context: ctx})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
