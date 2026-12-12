package main

import (
	"bytes"
	"flag"
	"runtime"
	"strings"
	"testing"
)

func TestNormalizedVersion(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		expects string
	}{
		{name: "dev unchanged", input: "dev", expects: "dev"},
		{name: "empty unchanged", input: "", expects: ""},
		{name: "prefixed unchanged", input: "v1.2.3", expects: "v1.2.3"},
		{name: "adds prefix", input: "1.2.3", expects: "v1.2.3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizedVersion(tt.input)
			if got != tt.expects {
				t.Fatalf("normalizedVersion(%q) = %q, want %q", tt.input, got, tt.expects)
			}
		})
	}
}

func TestVersionString(t *testing.T) {
	got := versionString("1.2.3")

	if !strings.HasPrefix(got, "ghorgsync version v1.2.3 (") {
		t.Fatalf("versionString prefix mismatch: %q", got)
	}

	if !strings.Contains(got, runtime.Version()) {
		t.Fatalf("versionString should include Go version %q: %q", runtime.Version(), got)
	}

	platform := runtime.GOOS + "/" + runtime.GOARCH
	if !strings.Contains(got, platform) {
		t.Fatalf("versionString should include platform %q: %q", platform, got)
	}

	if !strings.HasSuffix(got, ")") {
		t.Fatalf("versionString should end with ')': %q", got)
	}
}

func TestValidateDeletionFlags(t *testing.T) {
	for mask := 0; mask < 16; mask++ {
		deletion, clone, status, clean := mask&1 != 0, mask&2 != 0, mask&4 != 0, mask&8 != 0
		err := validateDeletionFlags(deletion, clone, status, clean)
		wantError := deletion && (clone || status || clean)
		if (err != nil) != wantError {
			t.Errorf("flags %04b: error = %v, want error %v", mask, err, wantError)
		}
	}
}

func TestValidateFlags(t *testing.T) {
	tests := []struct {
		name           string
		clone          bool
		status         bool
		clean          bool
		deleteArchived bool
		resetDiverged  bool
		force          bool
		dryRun         bool
		wantErr        bool
	}{
		{name: "default sync"},
		{name: "reset-diverged alone", resetDiverged: true},
		{name: "reset-diverged with dry-run", resetDiverged: true, dryRun: true},
		{name: "reset-diverged with clean", resetDiverged: true, clean: true},
		{name: "reset-diverged with delete-archived", resetDiverged: true, deleteArchived: true},
		{name: "reset-diverged with clone rejected", resetDiverged: true, clone: true, wantErr: true},
		{name: "reset-diverged with status rejected", resetDiverged: true, status: true, wantErr: true},
		{name: "reset-diverged with force rejected", resetDiverged: true, force: true, wantErr: true},
		{name: "bare dry-run rejected", dryRun: true, wantErr: true},
		{name: "bare force rejected", force: true, wantErr: true},
		{name: "clean with dry-run", clean: true, dryRun: true},
		{name: "delete-archived with force and dry-run", deleteArchived: true, force: true, dryRun: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFlags(tt.clone, tt.status, tt.clean, tt.deleteArchived, tt.resetDiverged, tt.force, tt.dryRun)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFlags() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestUsageSafetyBoundaries(t *testing.T) {
	var out bytes.Buffer
	flags := flag.NewFlagSet("ghorgsync", flag.ContinueOnError)
	flags.SetOutput(&out)
	flags.Bool("status", false, "Show local status")
	printUsage(&out, flags)
	for _, want := range []string{"Usage: ghorgsync [flags]", ".ghorgsync", "only reads local state", "normal sync still runs", "--reset-diverged", "--force", "-status"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
}

func TestOperationalExitCode(t *testing.T) {
	for _, count := range []int{0, 1, 3} {
		want := 0
		if count > 0 {
			want = 1
		}
		if got := operationalExitCode(count); got != want {
			t.Errorf("errors=%d: exit=%d, want %d", count, got, want)
		}
	}
}
