package reviewtransaction

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// These tests cover the process-boundary risk signal: a changed file that adds
// a process-spawn construct makes the assessment high with reason
// process_boundary. The scan is bounded, batched, driven by content, blind to
// the user's diff presentation settings, and it fails closed.

// k25BuildAndAssess snapshots the current changes of repo with the given
// intended-untracked list and assesses the snapshot's risk.
func k25BuildAndAssess(t *testing.T, repo string, untracked []string) RiskAssessment {
	t.Helper()
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: untracked})
	if err != nil {
		t.Fatal(err)
	}
	assessment, err := builder.AssessSnapshotRisk(context.Background(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return assessment
}

// k25ProcessBoundaryReason is the single reason a spawn in path should yield.
func k25ProcessBoundaryReason(path string) RiskReason {
	return RiskReason{Code: RiskReasonCode("process_boundary"), Signal: SignalShellProcess, Path: path}
}

// k25CommitThenEdit commits path with before and then rewrites it to after,
// leaving the edit unstaged.
func k25CommitThenEdit(t *testing.T, repo, path, before, after, message string) {
	t.Helper()
	writeSnapshotFile(t, repo, path, before)
	gitSnapshot(t, repo, "add", "--", path)
	gitSnapshot(t, repo, "commit", "-m", message)
	writeSnapshotFile(t, repo, path, after)
}

// paddedPolicyModule extends header with numbered comment lines up to exactly
// lines lines, newline-terminated. The padding never spawns anything.
func paddedPolicyModule(header []string, lines int) string {
	body := append([]string(nil), header...)
	for len(body) < lines {
		body = append(body, fmt.Sprintf("# policy line %03d", len(body)+1))
	}
	return strings.Join(body[:lines], "\n") + "\n"
}

// buildIssue1438Wrapper reproduces issue #1438: an executable Python module
// wrapping subprocess.run around one network-capable read-only Git command,
// padded to lines lines.
func buildIssue1438Wrapper(lines int) string {
	return paddedPolicyModule([]string{
		`"""Executable module wrapping subprocess.run with argv/cwd/timeout/env policy."""`,
		`import subprocess`,
		``,
		`def run_command(argv, cwd, timeout, env):`,
		`    completed = subprocess.run(argv, cwd=cwd, timeout=timeout, env=env, capture_output=True, check=True)`,
		`    return completed.stdout, completed.stderr`,
		``,
		`def ls_remote(url):`,
		`    return run_command(["git", "ls-remote", url], cwd=None, timeout=30, env={})`,
	}, lines)
}

func assertProcessBoundaryHigh(t *testing.T, repo, path string) {
	t.Helper()
	got := k25BuildAndAssess(t, repo, []string{})
	want := k25ProcessBoundaryReason(path)
	if got.Level != RiskHigh || !reflect.DeepEqual(got.Reasons, []RiskReason{want}) {
		t.Fatalf("AssessSnapshotRisk() = %#v, want high with %#v", got, want)
	}
}

func assertProcessBoundaryMedium(t *testing.T, repo string) {
	t.Helper()
	got := k25BuildAndAssess(t, repo, []string{})
	if got.Level != RiskMedium {
		t.Fatalf("assessment = %#v, want medium", got)
	}
	for _, reason := range got.Reasons {
		if reason.Code == RiskReasonProcessBoundary {
			t.Fatalf("unexpected process boundary: %#v", reason)
		}
	}
}

func TestProcessBoundaryInspectionIsBatchedAndBounded(t *testing.T) {
	repo := initSnapshotRepo(t)
	const spawning = "import subprocess\nsubprocess.run(argv)\n"
	writeSnapshotFile(t, repo, "tools/a.py", spawning)
	writeSnapshotFile(t, repo, "tools/b.py", spawning)
	builder := SnapshotBuilder{Repo: repo}
	snapshot, _ := builder.Build(context.Background(), Target{
		Kind:              TargetCurrentChanges,
		IntendedUntracked: []string{"tools/a.py", "tools/b.py"},
	})

	original := gitCommandContext
	t.Cleanup(func() {
		gitCommandContext = original
		processBoundaryScanByteLimit = 8 << 20
	})
	inspections := 0
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		// The runner prepends --no-replace-objects -C <repo>, so the
		// subcommand sits at index 3.
		if len(args) > 3 {
			switch args[3] {
			case "ls-tree", "grep", "show":
				inspections++
			}
		}
		return original(ctx, name, args...)
	}

	_, _ = builder.AssessSnapshotRisk(context.Background(), snapshot)
	if inspections > 4 {
		t.Fatalf("source inspection used %d Git subprocesses, want at most 4", inspections)
	}

	processBoundaryScanByteLimit = 16
	capped, _ := builder.AssessSnapshotRisk(context.Background(), snapshot)
	if capped.Level != RiskHigh || len(capped.Reasons) == 0 || capped.Reasons[0].Code != "process_scan_limit" {
		t.Fatalf("cap exhaustion assessment = %#v, want explicit high-risk process_scan_limit", capped)
	}
}

func TestAssessSnapshotRiskClassifiesUntrackedSubprocessWrapperHigh(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tools/procwrap/runner.py", buildIssue1438Wrapper(200))
	writeSnapshotFile(t, repo, "tools/procwrap/policy.py",
		paddedPolicyModule([]string{`"""Argv, cwd, timeout, and environment policy tables."""`}, 80))
	writeSnapshotFile(t, repo, "tools/procwrap/errors.py",
		paddedPolicyModule([]string{`"""Process output and error policy."""`}, 30))
	writeSnapshotFile(t, repo, "tools/procwrap/__init__.py",
		paddedPolicyModule([]string{`"""Package marker."""`}, 8))

	got := k25BuildAndAssess(t, repo, []string{
		"tools/procwrap/__init__.py",
		"tools/procwrap/errors.py",
		"tools/procwrap/policy.py",
		"tools/procwrap/runner.py",
	})
	if got.ChangedLines != 318 {
		t.Fatalf("ChangedLines = %d, want the 318-line reproduction", got.ChangedLines)
	}
	if got.Level != RiskHigh {
		t.Fatalf("AssessSnapshotRisk() level = %q with reasons %#v, want %q from the process-boundary content signal", got.Level, got.Reasons, RiskHigh)
	}
	want := []RiskReason{k25ProcessBoundaryReason("tools/procwrap/runner.py")}
	if !reflect.DeepEqual(got.Reasons, want) {
		t.Fatalf("Reasons = %#v, want %#v", got.Reasons, want)
	}
	if got.DominantLens != "" {
		t.Fatalf("DominantLens = %q, want empty for high risk", got.DominantLens)
	}
}

func TestAssessSnapshotRiskDetectsProcessBoundaryAcrossSupportedLanguages(t *testing.T) {
	for _, tc := range []struct{ name, path, content string }{
		{"Go exec", "tools/runner.go", "package tools\n\nfunc run() { exec(command) }\n"},
		{"Python subprocess", "tools/runner.py", "import subprocess\n\nsubprocess.run(argv)\n"},
		{"Ruby exec", "tools/runner.rb", "exec(command)\n"},
		{"Rust exec", "tools/runner.rs", "exec(command);\n"},
		{"C sharp Exec", "tools/runner.cs", "Exec(command);\n"},
		{"TypeScript exec", "tools/runner.ts", "exec(command);\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initSnapshotRepo(t)
			writeSnapshotFile(t, repo, tc.path, tc.content)
			got := k25BuildAndAssess(t, repo, []string{tc.path})
			want := k25ProcessBoundaryReason(tc.path)
			if got.Level != RiskHigh || !reflect.DeepEqual(got.Reasons, []RiskReason{want}) {
				t.Fatalf("AssessSnapshotRisk(%s) = %#v, want high with %#v", tc.path, got, want)
			}
		})
	}
}

func TestAssessSnapshotRiskDetectsProcessBoundaryInTrackedEdits(t *testing.T) {
	t.Run("modification adds a spawn construct", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		k25CommitThenEdit(t, repo, "tools/runner.go",
			"package tools\n\nfunc Run() error {\n\treturn nil\n}\n",
			"package tools\n\nimport \"os/exec\"\n\nfunc Run() error {\n\treturn exec.Command(\"git\", \"status\").Run()\n}\n",
			"neutral runner")
		assertProcessBoundaryHigh(t, repo, "tools/runner.go")
	})
	t.Run("deletion of a spawning module does not add a boundary", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tools/runner.py", "import subprocess\n\ndef run(argv):\n    return subprocess.run(argv)\n")
		gitSnapshot(t, repo, "add", "--", "tools/runner.py")
		gitSnapshot(t, repo, "commit", "-m", "spawning runner")
		gitSnapshot(t, repo, "rm", "--", "tools/runner.py")
		assertProcessBoundaryMedium(t, repo)
	})
}

func TestProcessBoundaryChangedLines(t *testing.T) {
	const (
		goSpawnGit = "package tools\nfunc run() { exec.Command(\"git\") }\n"
		tsBase     = "const x = 1;\n"
		tsShell    = "const x = 1;\nexecSync(cmd, { shell: true });\n"
	)
	for _, tc := range []struct {
		name, path, before, after string
		high                      bool
	}{
		{"unchanged spawn", "tools/runner.go", goSpawnGit + "var x = 1\n", goSpawnGit + "var x = 2\n", false},
		{"added shell spawn", "tools/runner.ts", tsBase, tsShell, true},
		{"edited spawn", "tools/runner.go", goSpawnGit, "package tools\nfunc run() { exec.Command(\"sh\") }\n", true},
		{"removed spawn", "tools/runner.go", goSpawnGit, "package tools\n", false},
		{"Go test", "tools/foo_test.go", "package tools\n", goSpawnGit, false},
		{"TS test", "tools/runner.test.ts", tsBase, tsShell, false},
		{"shebang retained", "tools/runner.py", "#!/usr/bin/env python3\nx = 1\n", "#!/usr/bin/env python3\nx = 2\n", true},
		// The added line's diff form is "+++counter++; ..."; a parser that
		// took every "+++" line for a file header would skip it.
		{"added line whose text starts with ++", "tools/runner.go", "package tools\n", "package tools\n++counter++; exec.Command(\"sh\")\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initSnapshotRepo(t)
			k25CommitThenEdit(t, repo, tc.path, tc.before, tc.after, "base")
			if tc.high {
				assertProcessBoundaryHigh(t, repo, tc.path)
			} else {
				assertProcessBoundaryMedium(t, repo)
			}
		})
	}
}

// Custom prefixes must not turn every change into a scan-limit high, a textconv
// driver must not hide the committed bytes, and a binary or -diff attribute
// must not reduce the patch to "Binary files differ".
func TestProcessBoundaryDiffScanIgnoresUserDiffPresentation(t *testing.T) {
	const hidden = "*.go diff=hide\n"
	for _, tc := range []struct {
		name       string
		attributes string
		config     [][2]string
	}{
		{"noprefix", hidden, [][2]string{{"diff.noprefix", "true"}}},
		{"mnemonic prefix", hidden, [][2]string{{"diff.mnemonicPrefix", "true"}}},
		{"custom prefixes", hidden, [][2]string{{"diff.srcPrefix", "old/"}, {"diff.dstPrefix", "new/"}}},
		{"textconv hides content", hidden, [][2]string{{"diff.hide.textconv", "true"}}},
		{"binary attribute", "*.go binary\n", nil},
		{"no-diff attribute", "*.go -diff\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initSnapshotRepo(t)
			writeSnapshotFile(t, repo, ".gitattributes", tc.attributes)
			writeSnapshotFile(t, repo, "tools/runner.go", "package tools\n")
			gitSnapshot(t, repo, "add", "--", ".gitattributes", "tools/runner.go")
			gitSnapshot(t, repo, "commit", "-m", "base")
			for _, pair := range tc.config {
				gitSnapshot(t, repo, "config", pair[0], pair[1])
			}
			writeSnapshotFile(t, repo, "tools/runner.go", "package tools\nfunc run() { exec.Command(\"sh\") }\n")
			assertProcessBoundaryHigh(t, repo, "tools/runner.go")
		})
	}
}

// Tiny blobs, but a diff (headers and markers) larger than the limit: the scan
// must report process_scan_limit, as the blob scan does, not an error.
func TestProcessBoundaryDiffScanFailsClosedOnOutputLimit(t *testing.T) {
	repo := initSnapshotRepo(t)
	k25CommitThenEdit(t, repo, "tools/f.go", "x=1\n", "x=2\n", "base")
	saved := processBoundaryScanByteLimit
	processBoundaryScanByteLimit = 20
	t.Cleanup(func() { processBoundaryScanByteLimit = saved })

	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := builder.AssessSnapshotRisk(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("AssessSnapshotRisk() error = %v, want fail-closed process_scan_limit instead of an error", err)
	}
	if got.Level != RiskHigh || len(got.Reasons) != 1 || got.Reasons[0].Code != RiskReasonProcessScanLimit {
		t.Fatalf("assessment = %#v, want high with a single process_scan_limit reason", got)
	}
}

// The near-miss rows show the token must stand alone. The comment-only row
// follows the dangerous-sink rule: a line that is only a comment describes a
// spawn rather than performing one.
func TestAssessSnapshotRiskProcessBoundaryNegativesAndDocumentedConservatism(t *testing.T) {
	for _, tc := range []struct {
		name, path, content string
		want                RiskLevel
	}{
		{"neutral module without spawn constructs stays medium", "tools/helper.py", "def subprocess_helper(value):\n    return value\n", RiskMedium},
		{"subprocess prefix near-miss stays medium", "tools/runner.py", "def run(argv):\n    return subprocessing.run(argv)\n", RiskMedium},
		{"exec prefix near-miss stays medium", "tools/runner.ts", "function run(command) {\n  return executor.run(command);\n}\n", RiskMedium},
		{"fixture directories stay outside semantic content scanning", "fixtures/runner.py", "import subprocess\n\ndef run(argv):\n    return subprocess.run(argv)\n", RiskMedium},
		{"documentation mentioning subprocess stays low", "docs/spawning.md", "Call subprocess.run with an explicit argv list.\n", RiskLow},
		{"comment-only mention stays medium", "tools/notes.py", "# This module will wrap subprocess.run in a follow-up.\nVALUE = 1\n", RiskMedium},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initSnapshotRepo(t)
			writeSnapshotFile(t, repo, tc.path, tc.content)
			got := k25BuildAndAssess(t, repo, []string{tc.path})
			if got.Level != tc.want {
				t.Fatalf("AssessSnapshotRisk() = %q with reasons %#v, want %q", got.Level, got.Reasons, tc.want)
			}
		})
	}
}

func TestAssessSnapshotRiskProcessBoundaryIsDeterministic(t *testing.T) {
	repo := initSnapshotRepo(t)
	const path = "tools/procwrap/runner.py"
	writeSnapshotFile(t, repo, path, buildIssue1438Wrapper(120))
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{path}})
	if err != nil {
		t.Fatal(err)
	}
	first, err := builder.AssessSnapshotRisk(context.Background(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	second, err := builder.AssessSnapshotRisk(context.Background(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same immutable snapshot produced different assessments:\n%#v\n%#v", first, second)
	}
}
