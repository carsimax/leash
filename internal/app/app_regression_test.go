package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
)

// holdCanonicalInstallStateLock takes the install-state lock for home the same
// way production does. The lock is non-blocking and non-reentrant, so any
// write site in this process fails fast until the returned lock is released.
func holdCanonicalInstallStateLock(t *testing.T, home string) *reviewtransaction.AuthorityFileLock {
	t.Helper()
	lockPath, err := statecoord.LockPath(home)
	if err != nil {
		t.Fatalf("install state lock path: %v", err)
	}
	lock, err := reviewtransaction.AcquireAuthorityFileLock(lockPath)
	if err != nil {
		t.Fatalf("acquire install state lock for contention: %v", err)
	}
	return lock
}

// #1809, site 2: persistAssignments must read the state again once it holds
// the lock, so a write that landed while it waited is merged, not clobbered.
func TestPersistAssignmentsReReadsLatestStateUnderLock(t *testing.T) {
	home := t.TempDir()
	held := holdCanonicalInstallStateLock(t, home)
	selection := model.Selection{
		ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"sdd-strong": model.ClaudeModelSonnet},
	}

	err := persistAssignments(home, selection)
	if err == nil || !strings.Contains(err.Error(), "acquire install state lock") {
		t.Fatalf("persistAssignments under contention = %v, want an acquire install state lock error", err)
	}

	// A concurrent writer lands while the lock is still held.
	if err := state.Write(home, state.InstallState{RDDMode: "on", Persona: "concurrent"}); err != nil {
		t.Fatalf("concurrent state write: %v", err)
	}
	if err := held.Release(); err != nil {
		t.Fatalf("release install state lock: %v", err)
	}

	if err := persistAssignments(home, selection); err != nil {
		t.Fatalf("persistAssignments after release: %v", err)
	}

	got, err := state.Read(home)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if got.ClaudeModelAssignments["sdd-strong"] != "sonnet" {
		t.Fatalf("assignments were not persisted: %#v", got.ClaudeModelAssignments)
	}
	if got.RDDMode != "on" || got.Persona != "concurrent" {
		t.Fatalf("concurrent writer's state was clobbered: RDDMode=%q Persona=%q", got.RDDMode, got.Persona)
	}
}

// equalUpgradeArgs compares two parsed argument sets, treating a nil and an
// empty filter list as the same.
func equalUpgradeArgs(a, b upgradeArgs) bool {
	if a.dryRun != b.dryRun || a.noBackup != b.noBackup {
		return false
	}
	return slices.Equal(a.toolFilter, b.toolFilter)
}

// #535: the upgrade parser walks its arguments once, honors "--" and rejects
// any unsupported option by its exact token.
func TestParseUpgradeArgs(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		want    upgradeArgs
		wantErr string
	}{
		{name: "empty args parses to zero state", args: nil, want: upgradeArgs{}},
		{name: "dry-run long flag sets dry-run only", args: []string{"--dry-run"}, want: upgradeArgs{dryRun: true}},
		{name: "dry-run short alias -n sets dry-run only", args: []string{"-n"}, want: upgradeArgs{dryRun: true}},
		{name: "no-backup flag sets noBackup only", args: []string{"--no-backup"}, want: upgradeArgs{noBackup: true}},
		{
			name: "all supported flags set together",
			args: []string{"--dry-run", "-n", "--no-backup"},
			want: upgradeArgs{dryRun: true, noBackup: true},
		},
		{
			name: "positional filters are preserved in order",
			args: []string{"tool-a", "tool-b"},
			want: upgradeArgs{toolFilter: []string{"tool-a", "tool-b"}},
		},
		{
			name: "supported flags and filters preserved together (spec scenario)",
			args: []string{"--dry-run", "-n", "--no-backup", "tool-a", "tool-b"},
			want: upgradeArgs{dryRun: true, noBackup: true, toolFilter: []string{"tool-a", "tool-b"}},
		},
		{
			name: "delimiter preserves trailing dash-prefixed filters",
			args: []string{"--dry-run", "--", "--not-a-flag"},
			want: upgradeArgs{dryRun: true, toolFilter: []string{"--not-a-flag"}},
		},
		{
			name:    "unsupported long option rejected with exact token",
			args:    []string{"--verbose"},
			wantErr: `unsupported upgrade argument: "--verbose"`,
		},
		{
			name:    "unsupported short option rejected with exact token",
			args:    []string{"-x"},
			wantErr: `unsupported upgrade argument: "-x"`,
		},
		{
			name:    "unsupported option rejected before any effect (first unsupported wins)",
			args:    []string{"--dry-run", "--bogus", "tool-a"},
			wantErr: `unsupported upgrade argument: "--bogus"`,
		},
		{
			name:    "unsupported option after positional filter still rejected",
			args:    []string{"tool-a", "--no-such-flag"},
			wantErr: `unsupported upgrade argument: "--no-such-flag"`,
		},
		{
			name:    "help long flag rejected as unsupported with exact token",
			args:    []string{"--help"},
			wantErr: `unsupported upgrade argument: "--help"`,
		},
		{
			name:    "help short flag rejected as unsupported with exact token",
			args:    []string{"-h"},
			wantErr: `unsupported upgrade argument: "-h"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseUpgradeArgs(tc.args)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("parseUpgradeArgs(%q) succeeded with %+v, want an error", tc.args, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
				}
				if !errors.Is(err, errUnsupportedUpgradeArgument) {
					t.Fatalf("error %v does not wrap errUnsupportedUpgradeArgument", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseUpgradeArgs(%q): %v", tc.args, err)
			}
			if !equalUpgradeArgs(got, tc.want) {
				t.Fatalf("parseUpgradeArgs(%q) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}
