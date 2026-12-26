package sync

import (
	"testing"
)

func TestDecideActions_DirtyRepo(t *testing.T) {
	d := DecideActions(true, "feature", "main")
	if !d.ShouldFetch {
		t.Error("should always fetch")
	}
	if d.ShouldCheckout {
		t.Error("should not checkout dirty repo")
	}
	if d.ShouldPull {
		t.Error("should not pull dirty repo")
	}
	if d.SkipReason == "" {
		t.Error("should have skip reason")
	}
}

func TestDecideActions_CleanOnDefaultBranch(t *testing.T) {
	d := DecideActions(false, "main", "main")
	if !d.ShouldFetch {
		t.Error("should fetch")
	}
	if d.ShouldCheckout {
		t.Error("should not checkout when already on default branch")
	}
	if !d.ShouldPull {
		t.Error("should pull clean repo")
	}
}

func TestDecideActions_CleanOnWrongBranch(t *testing.T) {
	d := DecideActions(false, "feature", "main")
	if !d.ShouldFetch {
		t.Error("should fetch")
	}
	if !d.ShouldCheckout {
		t.Error("should checkout when on wrong branch")
	}
	if !d.ShouldPull {
		t.Error("should pull after checkout")
	}
}

func TestDecideActions_DirtyOnDefaultBranch(t *testing.T) {
	d := DecideActions(true, "main", "main")
	if !d.ShouldFetch {
		t.Error("should always fetch")
	}
	if d.ShouldCheckout {
		t.Error("should not checkout dirty repo even on default branch")
	}
	if d.ShouldPull {
		t.Error("should not pull dirty repo")
	}
}

func TestParseGitStatus_Empty(t *testing.T) {
	files := ParseGitStatus("")
	if len(files) != 0 {
		t.Errorf("expected 0 files, got %d", len(files))
	}
}

func TestParseGitStatus_StagedFile(t *testing.T) {
	// "M  file.go" means staged modification
	files := ParseGitStatus("M  file.go\n")
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if !files[0].Staged {
		t.Error("expected staged")
	}
	if files[0].Unstaged {
		t.Error("expected not unstaged")
	}
	if files[0].Path != "file.go" {
		t.Errorf("expected file.go, got %s", files[0].Path)
	}
}

func TestParseGitStatus_UnstagedFile(t *testing.T) {
	// " M file.go" means unstaged modification
	files := ParseGitStatus(" M file.go\n")
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Staged {
		t.Error("expected not staged")
	}
	if !files[0].Unstaged {
		t.Error("expected unstaged")
	}
	if files[0].Path != "file.go" {
		t.Errorf("expected file.go, got %s", files[0].Path)
	}
}

func TestParseGitStatus_UntrackedFile(t *testing.T) {
	// "?? new.txt" means untracked
	files := ParseGitStatus("?? new.txt\n")
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Staged {
		t.Error("untracked should not be staged")
	}
	if !files[0].Unstaged {
		t.Error("untracked should be unstaged")
	}
}

func TestParseGitStatus_MixedFiles(t *testing.T) {
	input := "M  staged.go\n M unstaged.go\n?? new.txt\n"
	files := ParseGitStatus(input)
	if len(files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(files))
	}
}

func TestParseGitStatus_UninitializedSubmodule(t *testing.T) {
	// An uninitialized submodule shows as "?? submodule-dir/" in git status --porcelain.
	// Once initialized via `git submodule update --init`, it disappears from status output.
	files := ParseGitStatus("?? vendor/some-lib/\n")
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Staged {
		t.Error("uninitialized submodule should not be staged")
	}
	if !files[0].Unstaged {
		t.Error("uninitialized submodule should be unstaged")
	}
	if files[0].Path != "vendor/some-lib/" {
		t.Errorf("expected vendor/some-lib/, got %s", files[0].Path)
	}
}

func TestIsDiverged(t *testing.T) {
	tests := []struct {
		name   string
		ahead  int
		behind int
		want   bool
	}{
		{name: "up to date", ahead: 0, behind: 0, want: false},
		{name: "local ahead only (unpushed work)", ahead: 2, behind: 0, want: false},
		{name: "behind only (fast-forwardable)", ahead: 0, behind: 3, want: false},
		{name: "diverged 1 and 1", ahead: 1, behind: 1, want: true},
		{name: "diverged many", ahead: 4, behind: 2, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsDiverged(tt.ahead, tt.behind); got != tt.want {
				t.Errorf("IsDiverged(%d, %d) = %v, want %v", tt.ahead, tt.behind, got, tt.want)
			}
		})
	}
}

func TestParseAheadBehind(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantAhead  int
		wantBehind int
		wantErr    bool
	}{
		{name: "tab separated", input: "1\t2\n", wantAhead: 1, wantBehind: 2},
		{name: "space separated", input: "0 5", wantAhead: 0, wantBehind: 5},
		{name: "zeros", input: "0\t0\n", wantAhead: 0, wantBehind: 0},
		{name: "empty", input: "", wantErr: true},
		{name: "single field", input: "1\n", wantErr: true},
		{name: "non-numeric ahead", input: "x\t1", wantErr: true},
		{name: "non-numeric behind", input: "1\ty", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ahead, behind, err := parseAheadBehind(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseAheadBehind(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if !tt.wantErr && (ahead != tt.wantAhead || behind != tt.wantBehind) {
				t.Errorf("parseAheadBehind(%q) = (%d, %d), want (%d, %d)", tt.input, ahead, behind, tt.wantAhead, tt.wantBehind)
			}
		})
	}
}
