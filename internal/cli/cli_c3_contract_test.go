package cli

// Characterization tests for unit C3 of internal/cli (the compatibility
// skills refresh and its directory writer, `lsh doctor`, and
// `lsh codegraph`). They pin what docs/specs/go/cli-c3.md states. No real
// external tool runs here: git, codegraph and the probed tools are stand-in
// scripts or stubs, and PATH never reaches a real git.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/doctor"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func contractC3Dir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func contractC3Home(t *testing.T) string {
	t.Helper()
	home := contractC3Dir(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LSH_HOME", "")
	return home
}

func contractC3WriteFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func contractC3ReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func contractC3ErrorIs(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v\nwant    %s", err, want)
	}
}

func contractC3Equal(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s =\n%s\nwant\n%s", what, got, want)
	}
}

// contractC3Tree lists every path below root as "<kind> <mode> <rel>", with
// file contents hashed away into their length, so two listings compare equal
// only when nothing was created, removed, retyped or resized.
func contractC3Tree(t *testing.T, root string) []string {
	t.Helper()
	var lines []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		lines = append(lines, fmt.Sprintf("%s %d %s", info.Mode(), info.Size(), rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(lines)
	return lines
}

// ─── compatibility skills refresh ───────────────────────────────────────────

func contractC3Selection() model.Selection {
	return model.Selection{
		Components: []model.ComponentID{model.ComponentSkills},
		Skills:     []model.SkillID{model.SkillGoTesting},
	}
}

func contractC3Step(home string, changed *[]string) compatibilitySkillsRefreshStep {
	selection := contractC3Selection()
	return compatibilitySkillsRefreshStep{homeDir: home, components: selection.Components, selection: selection, changedFiles: changed}
}

func TestContractC3CompatibilityStepIdentityAndPlatformSwitches(t *testing.T) {
	if got := (compatibilitySkillsRefreshStep{}).ID(); got != "compatibility-skills-refresh" {
		t.Fatalf("default ID = %q", got)
	}
	if got := (compatibilitySkillsRefreshStep{id: "sync:compatibility-skills-refresh"}).ID(); got != "sync:compatibility-skills-refresh" {
		t.Fatalf("ID = %q", got)
	}
	if usesAnchoredCompatibilityTransaction() {
		t.Fatal("this platform must not use the anchored transaction")
	}
	transaction, err := newCompatibilityRefreshTransaction(t.TempDir(), []model.ComponentID{model.ComponentSkills}, contractC3Selection())
	if transaction != nil || err != nil {
		t.Fatalf("transaction = %v, %v; want nil, nil", transaction, err)
	}
	if !needsCompatibilitySkillsRefresh([]model.ComponentID{model.ComponentEngram, model.ComponentSkills}) {
		t.Fatal("skills component must need the refresh")
	}
	if needsCompatibilitySkillsRefresh([]model.ComponentID{model.ComponentEngram, model.ComponentPersona}) || needsCompatibilitySkillsRefresh(nil) {
		t.Fatal("the refresh is only for the skills component")
	}
}

func TestContractC3CompatibilityRefreshIsOptIn(t *testing.T) {
	elsewhere := contractC3Dir(t)
	for name, prepare := range map[string]func(t *testing.T, home string){
		"nothing": func(*testing.T, string) {},
		".agents without skills": func(t *testing.T, home string) {
			contractC3WriteFile(t, filepath.Join(home, ".agents", "note"), "x", 0o644)
		},
		".agents is a file": func(t *testing.T, home string) { contractC3WriteFile(t, filepath.Join(home, ".agents"), "x", 0o644) },
		".agents/skills is a file": func(t *testing.T, home string) {
			contractC3WriteFile(t, filepath.Join(home, ".agents", "skills"), "x", 0o644)
		},
		".agents is a symlink to a tree": func(t *testing.T, home string) { contractC3Symlink(t, elsewhere, filepath.Join(home, ".agents")) },
		".agents/skills is a symlink": func(t *testing.T, home string) {
			if err := os.Mkdir(filepath.Join(home, ".agents"), 0o755); err != nil {
				t.Fatal(err)
			}
			contractC3Symlink(t, elsewhere, filepath.Join(home, ".agents", "skills"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.MkdirAll(filepath.Join(elsewhere, "skills"), 0o755); err != nil {
				t.Fatal(err)
			}
			home := contractC3Home(t)
			prepare(t, home)
			before := contractC3Tree(t, home)
			beforeElsewhere := contractC3Tree(t, elsewhere)

			var changed []string
			step := contractC3Step(home, &changed)
			if err := step.Run(); err != nil {
				t.Fatal(err)
			}
			if err := step.Rollback(); err != nil {
				t.Fatal(err)
			}
			if len(changed) != 0 {
				t.Fatalf("changed = %v", changed)
			}
			if after := contractC3Tree(t, home); !reflect.DeepEqual(before, after) {
				t.Fatalf("home changed:\n%v\n%v", before, after)
			}
			if after := contractC3Tree(t, elsewhere); !reflect.DeepEqual(beforeElsewhere, after) {
				t.Fatalf("symlink target changed:\n%v\n%v", beforeElsewhere, after)
			}
			refreshable, err := compatibilitySkillsRefreshable(home, contractC3Selection())
			if refreshable || err != nil {
				t.Fatalf("refreshable = %v, %v", refreshable, err)
			}
			dir, ok, err := compatibilitySkillsDir(home)
			if dir != filepath.Join(home, ".agents", "skills") || ok || err != nil {
				t.Fatalf("compatibilitySkillsDir = %q, %v, %v", dir, ok, err)
			}
		})
	}
}

func contractC3Symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestContractC3CompatibilityRefreshWritesSelectedSkillsAndIsIdempotent(t *testing.T) {
	home := contractC3Home(t)
	skillDir := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	selection := contractC3Selection()

	dir, ok, err := compatibilitySkillsDir(home)
	if dir != skillDir || !ok || err != nil {
		t.Fatalf("compatibilitySkillsDir = %q, %v, %v", dir, ok, err)
	}
	if refreshable, err := compatibilitySkillsRefreshable(home, selection); !refreshable || err != nil {
		t.Fatalf("refreshable = %v, %v", refreshable, err)
	}
	if refreshable, _ := compatibilitySkillsRefreshable(home, model.Selection{Skills: selection.Skills}); refreshable {
		t.Fatal("a selection without the skills component is not refreshable")
	}

	planned, err := compatibilitySkillFiles(skillDir, selection.Components, selection)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := compatibilitySkillPaths(skillDir, selection.Components, selection)
	if err != nil || !reflect.DeepEqual(planned, listed) || !sort.StringsAreSorted(planned) {
		t.Fatalf("planned = %v\nlisted = %v (%v)", planned, listed, err)
	}
	skillFiles, err := skills.DirectoryPaths(skillDir, selection.Skills, "")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := skills.SharedReferencePaths(skillDir)
	if err != nil {
		t.Fatal(err)
	}
	retired := skills.RetiredSharedReferencePaths(skillDir)
	wantPlanned := append(append(append([]string{}, skillFiles...), shared...), retired...)
	sort.Strings(wantPlanned)
	if !reflect.DeepEqual(planned, wantPlanned) || len(skillFiles) == 0 || len(shared) == 0 || len(retired) == 0 {
		t.Fatalf("planned = %v, want %v", planned, wantPlanned)
	}
	if none, err := compatibilitySkillFiles(skillDir, []model.ComponentID{model.ComponentEngram}, selection); err != nil || len(none) != 0 {
		t.Fatalf("paths without the skills component = %v, %v", none, err)
	}

	// A stale file is replaced and a retired shared reference goes away.
	stale := filepath.Join(skillDir, string(model.SkillGoTesting), "SKILL.md")
	contractC3WriteFile(t, stale, "stale", 0o600)
	contractC3WriteFile(t, retired[0], "retired", 0o644)
	contractC3WriteFile(t, filepath.Join(skillDir, "mine", "SKILL.md"), "user skill", 0o644)

	var changed []string
	step := contractC3Step(home, &changed)
	if err := step.Run(); err != nil {
		t.Fatal(err)
	}
	wantWritten := append(append([]string{}, skillFiles...), shared...)
	sort.Strings(wantWritten)
	gotChanged := append([]string{}, changed...)
	sort.Strings(gotChanged)
	for _, path := range wantWritten {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			t.Fatalf("%s: %v %v", path, info, err)
		}
		if !contractC3Contains(gotChanged, path) {
			t.Fatalf("changed files %v miss %s", gotChanged, path)
		}
	}
	if contractC3ReadFile(t, stale) == "stale" {
		t.Fatal("stale skill file kept")
	}
	if _, err := os.Lstat(retired[0]); !os.IsNotExist(err) {
		t.Fatalf("retired shared reference still present: %v", err)
	}
	contractC3Equal(t, "user skill", contractC3ReadFile(t, filepath.Join(skillDir, "mine", "SKILL.md")), "user skill")
	for _, line := range contractC3Tree(t, skillDir) {
		if strings.Contains(line, ".lsh-") {
			t.Fatalf("temporary file left behind: %s", line)
		}
	}

	// Second run: byte-identical tree and nothing reported.
	before := contractC3Tree(t, home)
	var again []string
	if err := contractC3Step(home, &again).Run(); err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 || !reflect.DeepEqual(before, contractC3Tree(t, home)) {
		t.Fatalf("second run changed %v", again)
	}
	// The step works without a place to report changes, and without the skills component it writes nothing.
	if err := (compatibilitySkillsRefreshStep{homeDir: home, components: selection.Components, selection: selection}).Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(skillDir, string(model.SkillGoTesting))); err != nil {
		t.Fatal(err)
	}
	withoutSkills := compatibilitySkillsRefreshStep{homeDir: home, components: []model.ComponentID{model.ComponentEngram}, selection: selection, changedFiles: &again}
	if err := withoutSkills.Run(); err != nil || len(again) != 0 {
		t.Fatalf("run without skills: %v %v", err, again)
	}
	if _, err := os.Lstat(filepath.Join(skillDir, string(model.SkillGoTesting))); !os.IsNotExist(err) {
		t.Fatalf("skill written without the skills component: %v", err)
	}
}

func contractC3Contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestContractC3CompatibilityRefreshRefusesUnsafeDestinations(t *testing.T) {
	const rerun = ", then rerun lsh install or lsh sync"
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, skillDir, outside string) string
		want    func(path string) string
	}{
		{
			name: "destination is a symlink",
			prepare: func(t *testing.T, skillDir, outside string) string {
				path := filepath.Join(skillDir, string(model.SkillGoTesting), "SKILL.md")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				contractC3Symlink(t, filepath.Join(outside, "victim"), path)
				return path
			},
			want: func(path string) string {
				return fmt.Sprintf("compatibility destination %q must be a regular file; replace it with a regular file or remove it", path) + rerun
			},
		},
		{
			name: "destination is a directory",
			prepare: func(t *testing.T, skillDir, outside string) string {
				path := filepath.Join(skillDir, string(model.SkillGoTesting), "SKILL.md")
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
				return path
			},
			want: func(path string) string {
				return fmt.Sprintf("compatibility destination %q must be a regular file; replace it with a regular file or remove it", path) + rerun
			},
		},
		{
			name: "skill directory is a symlink",
			prepare: func(t *testing.T, skillDir, outside string) string {
				path := filepath.Join(skillDir, string(model.SkillGoTesting))
				contractC3Symlink(t, outside, path)
				return path
			},
			want: func(path string) string {
				return fmt.Sprintf("compatibility destination ancestor %q must be a physical directory; replace it with a physical directory", path) + rerun
			},
		},
		{
			name: "skill directory is a file",
			prepare: func(t *testing.T, skillDir, outside string) string {
				path := filepath.Join(skillDir, string(model.SkillGoTesting))
				contractC3WriteFile(t, path, "x", 0o644)
				return path
			},
			want: func(path string) string {
				return fmt.Sprintf("compatibility destination ancestor %q must be a physical directory; replace it with a physical directory", path) + rerun
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := contractC3Home(t)
			outside := contractC3Dir(t)
			contractC3WriteFile(t, filepath.Join(outside, "victim"), "untouched", 0o644)
			skillDir := filepath.Join(home, ".agents", "skills")
			if err := os.MkdirAll(skillDir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := tc.prepare(t, skillDir, outside)
			before, beforeOutside := contractC3Tree(t, home), contractC3Tree(t, outside)

			var changed []string
			contractC3ErrorIs(t, contractC3Step(home, &changed).Run(), tc.want(path))
			if len(changed) != 0 {
				t.Fatalf("changed = %v", changed)
			}
			if !reflect.DeepEqual(before, contractC3Tree(t, home)) || !reflect.DeepEqual(beforeOutside, contractC3Tree(t, outside)) {
				t.Fatal("a refused refresh changed files")
			}
			contractC3Equal(t, "victim", contractC3ReadFile(t, filepath.Join(outside, "victim")), "untouched")
			_, err := compatibilitySkillFiles(skillDir, contractC3Selection().Components, contractC3Selection())
			contractC3ErrorIs(t, err, tc.want(path))
		})
	}
}

func TestContractC3CompatibilityRefreshReportsInspectionFailures(t *testing.T) {
	home := contractC3Home(t)
	skillDir := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	failOn := ""
	original := lstatCompatibilityDestination
	lstatCompatibilityDestination = func(path string) (os.FileInfo, error) {
		if path == failOn {
			return nil, errors.New("inspection refused")
		}
		return original(path)
	}
	t.Cleanup(func() { lstatCompatibilityDestination = original })

	failOn = filepath.Join(home, ".agents")
	contractC3ErrorIs(t, contractC3Step(home, nil).Run(), fmt.Sprintf("stat compatibility skills parent directory %q: inspection refused", failOn))
	_, err := compatibilitySkillsRefreshable(home, contractC3Selection())
	contractC3ErrorIs(t, err, fmt.Sprintf("stat compatibility skills parent directory %q: inspection refused", failOn))

	failOn = skillDir
	contractC3ErrorIs(t, contractC3Step(home, nil).Run(), fmt.Sprintf("stat compatibility skills directory %q: inspection refused", failOn))

	failOn = filepath.Join(skillDir, string(model.SkillGoTesting))
	if err := os.Mkdir(failOn, 0o755); err != nil {
		t.Fatal(err)
	}
	contractC3ErrorIs(t, contractC3Step(home, nil).Run(), fmt.Sprintf("stat compatibility destination ancestor %q: inspection refused", failOn))

	failOn = filepath.Join(skillDir, string(model.SkillGoTesting), "SKILL.md")
	contractC3ErrorIs(t, contractC3Step(home, nil).Run(), fmt.Sprintf("stat compatibility destination %q: inspection refused", failOn))
	if entries, _ := os.ReadDir(filepath.Dir(failOn)); len(entries) != 0 {
		t.Fatalf("failed refresh wrote %d entries", len(entries))
	}
}

type contractC3Transaction struct {
	calls       []string
	runErr      error
	rollbackErr error
}

func (c *contractC3Transaction) Run() error {
	c.calls = append(c.calls, "run")
	return c.runErr
}

func (c *contractC3Transaction) Rollback() error {
	c.calls = append(c.calls, "rollback")
	return c.rollbackErr
}
func (c *contractC3Transaction) ChangedFiles() []string { return nil }
func (c *contractC3Transaction) Close() error {
	c.calls = append(c.calls, "close")
	return nil
}

func TestContractC3CompatibilityAnchoredStepDelegatesToTransaction(t *testing.T) {
	home := contractC3Home(t)
	if err := os.MkdirAll(filepath.Join(home, ".agents", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := contractC3Tree(t, home)

	transaction := &contractC3Transaction{}
	var changed []string
	step := contractC3Step(home, &changed)
	step.anchored = true
	step.transaction = transaction
	if err := step.Run(); err != nil {
		t.Fatal(err)
	}
	if err := step.Rollback(); err != nil {
		t.Fatal(err)
	}
	transaction.runErr, transaction.rollbackErr = errors.New("run failed"), errors.New("rollback failed")
	contractC3ErrorIs(t, step.Run(), "run failed")
	contractC3ErrorIs(t, step.Rollback(), "rollback failed")
	if !reflect.DeepEqual(transaction.calls, []string{"run", "rollback", "run", "rollback"}) || len(changed) != 0 {
		t.Fatalf("calls = %v, changed = %v", transaction.calls, changed)
	}

	// Anchored without a transaction does nothing; unanchored never rolls back through one.
	step.transaction = nil
	if err := step.Run(); err != nil {
		t.Fatal(err)
	}
	if err := step.Rollback(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, contractC3Tree(t, home)) {
		t.Fatal("an anchored step wrote the compatibility tree itself")
	}
	unanchored := contractC3Step(home, nil)
	unanchored.transaction = transaction
	if err := unanchored.Rollback(); err != nil || len(transaction.calls) != 4 {
		t.Fatalf("unanchored rollback: %v, calls %v", err, transaction.calls)
	}
}

func contractC3Writer(t *testing.T, home string) (compatibilityDirectoryWriter, string) {
	t.Helper()
	skillDir := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writer, err := newCompatibilityDirectoryWriter(home, skillDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	return writer, skillDir
}

func TestContractC3CompatibilityWriterWritesAtomically(t *testing.T) {
	home := contractC3Home(t)
	writer, skillDir := contractC3Writer(t, home)
	path := filepath.Join(skillDir, "alpha", "nested", "SKILL.md")

	result, err := writer.Write(path, []byte("one"), 0o644)
	if err != nil || result != (filemerge.WriteResult{Changed: true, Created: true}) {
		t.Fatalf("create = %+v, %v", result, err)
	}
	contractC3Equal(t, "content", contractC3ReadFile(t, path), "one")
	for _, dir := range []string{filepath.Join(skillDir, "alpha"), filepath.Join(skillDir, "alpha", "nested")} {
		if info, err := os.Lstat(dir); err != nil || info.Mode().Perm() != 0o700 || !info.IsDir() {
			t.Fatalf("%s mode = %v, %v", dir, info, err)
		}
	}

	result, err = writer.Write(path, []byte("one"), 0o600)
	if err != nil || result != (filemerge.WriteResult{}) {
		t.Fatalf("unchanged = %+v, %v", result, err)
	}
	if info, _ := os.Lstat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("an unchanged write altered the mode: %v", info.Mode())
	}

	result, err = writer.Write(path, []byte("two"), 0o600)
	if err != nil || result != (filemerge.WriteResult{Changed: true}) {
		t.Fatalf("replace = %+v, %v", result, err)
	}
	contractC3Equal(t, "content", contractC3ReadFile(t, path), "two")
	if info, _ := os.Lstat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("replaced file mode = %v", info.Mode())
	}

	// The requested mode is applied exactly, whatever the umask.
	executable := filepath.Join(skillDir, "tool.sh")
	if _, err := writer.Write(executable, []byte("#!/bin/sh\n"), 0o777); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(executable); info.Mode().Perm() != 0o777 {
		t.Fatalf("mode = %v", info.Mode())
	}
	empty := filepath.Join(skillDir, "empty")
	if result, err := writer.Write(empty, nil, 0o644); err != nil || !result.Created {
		t.Fatalf("empty file: %+v %v", result, err)
	}
	if result, err := writer.Write(empty, []byte{}, 0o644); err != nil || result.Changed {
		t.Fatalf("empty rewrite: %+v %v", result, err)
	}
	for _, line := range contractC3Tree(t, skillDir) {
		if strings.Contains(line, ".lsh-") {
			t.Fatalf("temporary file left behind: %s", line)
		}
	}
}

func TestContractC3CompatibilityWriterRefusals(t *testing.T) {
	home := contractC3Home(t)
	outside := contractC3Dir(t)
	contractC3WriteFile(t, filepath.Join(outside, "victim"), "untouched", 0o644)
	writer, skillDir := contractC3Writer(t, home)

	for _, path := range []string{skillDir, filepath.Join(home, ".agents", "elsewhere"), filepath.Join(skillDir, "..", "up"), "relative/SKILL.md"} {
		_, err := writer.Write(path, []byte("x"), 0o644)
		contractC3ErrorIs(t, err, fmt.Sprintf("compatibility destination %q escapes %q", path, skillDir))
	}

	contractC3Symlink(t, filepath.Join(outside, "victim"), filepath.Join(skillDir, "link"))
	_, err := writer.Write(filepath.Join(skillDir, "link"), []byte("x"), 0o644)
	contractC3ErrorIs(t, err, `open physical compatibility destination "link": too many levels of symbolic links`)
	contractC3Equal(t, "victim", contractC3ReadFile(t, filepath.Join(outside, "victim")), "untouched")

	contractC3Symlink(t, outside, filepath.Join(skillDir, "linked-dir"))
	_, err = writer.Write(filepath.Join(skillDir, "linked-dir", "SKILL.md"), []byte("x"), 0o644)
	if err == nil || !strings.HasPrefix(err.Error(), `open physical compatibility directory "linked-dir": `) {
		t.Fatalf("symlinked parent: %v", err)
	}
	if _, statErr := os.Lstat(filepath.Join(outside, "SKILL.md")); !os.IsNotExist(statErr) {
		t.Fatal("wrote through a symlinked directory")
	}

	if err := os.Mkdir(filepath.Join(skillDir, "is-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = writer.Write(filepath.Join(skillDir, "is-dir"), []byte("x"), 0o644)
	contractC3ErrorIs(t, err, `compatibility destination "is-dir" must be a regular file`)

	contractC3WriteFile(t, filepath.Join(skillDir, "plain"), "x", 0o644)
	_, err = writer.Write(filepath.Join(skillDir, "plain", "SKILL.md"), []byte("x"), 0o644)
	if err == nil || !strings.HasPrefix(err.Error(), `open physical compatibility directory "plain": `) {
		t.Fatalf("file as parent: %v", err)
	}

	big := filepath.Join(skillDir, "big")
	contractC3WriteFile(t, big, "", 0o644)
	if err := os.Truncate(big, 16<<20+1); err != nil {
		t.Fatal(err)
	}
	_, err = writer.Write(big, []byte("x"), 0o644)
	contractC3ErrorIs(t, err, `compatibility destination "big" exceeds max atomic compare size 16777216 bytes`)
	if info, _ := os.Lstat(big); info.Size() != 16<<20+1 {
		t.Fatal("oversized destination was replaced")
	}
	for _, line := range contractC3Tree(t, skillDir) {
		if strings.Contains(line, ".lsh-") {
			t.Fatalf("temporary file left behind: %s", line)
		}
	}
}

func TestContractC3CompatibilityWriterNeedsPhysicalRoot(t *testing.T) {
	home := contractC3Home(t)
	skillDir := filepath.Join(home, ".agents", "skills")

	_, err := newCompatibilityDirectoryWriter(filepath.Join(home, "missing"), skillDir)
	contractC3ErrorIs(t, err, fmt.Sprintf("open compatibility home directory %q: no such file or directory", filepath.Join(home, "missing")))

	_, err = newCompatibilityDirectoryWriter(home, skillDir)
	contractC3ErrorIs(t, err, `open physical compatibility directory ".agents": no such file or directory`)

	if err := os.Mkdir(filepath.Join(home, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = newCompatibilityDirectoryWriter(home, skillDir)
	contractC3ErrorIs(t, err, `open physical compatibility directory "skills": no such file or directory`)

	outside := contractC3Dir(t)
	contractC3Symlink(t, outside, skillDir)
	_, err = newCompatibilityDirectoryWriter(home, skillDir)
	if err == nil || !strings.HasPrefix(err.Error(), `open physical compatibility directory "skills": `) {
		t.Fatalf("symlinked root: %v", err)
	}
}

// ─── doctor ─────────────────────────────────────────────────────────────────

type contractC3Doctor struct {
	home       string
	lookPath   map[string]string // tool -> resolved path; missing means not found
	pathDirs   []string
	probeErr   map[string]error
	probed     []string
	free       int64
	freeErr    error
	freeAsked  []string
	executable string
	execErr    error
	stdio      func(timeout time.Duration, command string, args []string) error
	httpStatus int
	httpErr    error
	httpAsked  []string
}

// contractC3NewDoctor replaces every doctor injection point with a recording
// stub describing a healthy machine, and takes git off PATH.
func contractC3NewDoctor(t *testing.T) *contractC3Doctor {
	t.Helper()
	d := &contractC3Doctor{
		home:       contractC3Home(t),
		lookPath:   map[string]string{"lsh": "/fake/bin/lsh", "engram": "/fake/bin/engram", "claude": "/fake/bin/claude"},
		probeErr:   map[string]error{},
		free:       2048 << 20,
		executable: "/fake/bin/lsh",
		httpStatus: 200,
	}
	t.Setenv("PATH", contractC3Dir(t))
	t.Setenv("ENGRAM_BASE_URL", "")
	t.Chdir(contractC3Dir(t))

	originalHome, originalLook, originalDirs := osUserHomeDirDoctor, lookPathFn, pathDirsFn
	originalProbe, originalFree, originalExec := doctorToolProbeFn, availableBytesFn, osExecutableDoctor
	originalStdio, originalHTTP, originalRead := engramProbeStdioFn, httpGetFn, doctorReadStateFn
	t.Cleanup(func() {
		osUserHomeDirDoctor, lookPathFn, pathDirsFn = originalHome, originalLook, originalDirs
		doctorToolProbeFn, availableBytesFn, osExecutableDoctor = originalProbe, originalFree, originalExec
		engramProbeStdioFn, httpGetFn, doctorReadStateFn = originalStdio, originalHTTP, originalRead
	})
	osUserHomeDirDoctor = func() (string, error) { return d.home, nil }
	lookPathFn = func(tool string) (string, error) {
		if path, ok := d.lookPath[tool]; ok {
			return path, nil
		}
		return "", errors.New("not on PATH")
	}
	pathDirsFn = func() []string { return d.pathDirs }
	doctorToolProbeFn = func(_ context.Context, tool, path string) error {
		d.probed = append(d.probed, tool+"@"+path)
		return d.probeErr[tool]
	}
	availableBytesFn = func(dir string) (int64, error) {
		d.freeAsked = append(d.freeAsked, dir)
		return d.free, d.freeErr
	}
	osExecutableDoctor = func() (string, error) { return d.executable, d.execErr }
	engramProbeStdioFn = func(_ context.Context, timeout time.Duration, command string, args ...string) error {
		if d.stdio == nil {
			t.Errorf("unexpected stdio probe of %s %v", command, args)
			return nil
		}
		return d.stdio(timeout, command, args)
	}
	httpGetFn = func(url string, timeout time.Duration) (int, error) {
		d.httpAsked = append(d.httpAsked, fmt.Sprintf("%s %s", url, timeout))
		return d.httpStatus, d.httpErr
	}
	return d
}

func (d *contractC3Doctor) run(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if err := RunDoctor(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// contractC3Check renders one report row the way `lsh doctor` prints it.
func contractC3Check(icon, name, detail, remedy string) string {
	row := "  " + icon + "  " + name + strings.Repeat(" ", 30-len(name)) + " " + detail + "\n"
	if remedy != "" {
		row += "       Remedy: " + remedy + "\n"
	}
	return row
}

func contractC3RequireRow(t *testing.T, output, row string) {
	t.Helper()
	if !strings.Contains(output, row) {
		t.Fatalf("report misses\n%s\nin\n%s", row, output)
	}
}

func (d *contractC3Doctor) writeState(t *testing.T, s state.InstallState) {
	t.Helper()
	if err := state.Write(d.home, s); err != nil {
		t.Fatal(err)
	}
}

func contractC3Version() string {
	version, _ := reviewLshVersionAndCommit()
	return version
}

func TestContractC3DoctorFirstRunReport(t *testing.T) {
	d := contractC3NewDoctor(t)
	output := d.run(t)

	statePath := filepath.Join(d.home, ".lsh", "state.json")
	lines := strings.Split(output, "\n")
	rdd := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "  receipt-driven development: ") {
			rdd = line
		}
	}
	if rdd == "" {
		t.Fatalf("no receipt-driven development line in\n%s", output)
	}
	want := "lsh doctor — system health check\n" +
		"=======================================\n" +
		"\n" +
		"  [ok]  tool:lsh                       lsh found at /fake/bin/lsh; invoked executable: /fake/bin/lsh (version " + contractC3Version() + ")\n" +
		"  [ok]  tool:engram                    engram found at /fake/bin/engram\n" +
		"  [!!]  state:json                     state file not found at " + statePath + " (expected for first-time install)\n" +
		"       Remedy: Run 'lsh install' to create initial state\n" +
		"  [ok]  installed:asset_version        no state file found — asset version check skipped\n" +
		"  [!!]  engram:reachable               engram MCP not probed: no persisted MCP configuration found for installed agents\n" +
		"       Remedy: Run 'lsh sync' to restore the Engram MCP configuration\n" +
		"  [ok]  disk:space                     2048 MB free on " + filepath.Join(d.home, ".lsh") + " filesystem\n" +
		"\n" +
		"Summary: 4 passed, 0 failed, 2 warnings\n" +
		"Status:  degraded\n" +
		"\n" +
		"Claude status (informational)\n" +
		"-----------------------------\n" +
		"  settings.json: not found at " + filepath.Join(d.home, ".claude", "settings.json") + "\n" +
		"  missing hook: lsh guard pre-tool (PreToolUse)\n" +
		"  missing hook: lsh guard post-tool (PostToolUse)\n" +
		"  missing hook: lsh guard prompt (UserPromptSubmit)\n" +
		"  missing hook: lsh session start (SessionStart)\n" +
		"  missing hook: lsh session end (SessionEnd)\n" +
		"  orchestrator layout: missing (no lsh rules or skills)\n" +
		"  agent lsh-explore: missing\n" +
		"  agent lsh-work: missing\n" +
		"  agent lsh-verify: missing\n" +
		rdd + "\n" +
		"  session scratch ledgers: 0\n"
	contractC3Equal(t, "report", output, want)

	if !reflect.DeepEqual(d.probed, []string{"lsh@/fake/bin/lsh", "engram@/fake/bin/engram"}) {
		t.Fatalf("probed = %v", d.probed)
	}
	if !reflect.DeepEqual(d.freeAsked, []string{filepath.Join(d.home, ".lsh")}) || len(d.httpAsked) != 0 {
		t.Fatalf("free asked %v, http asked %v", d.freeAsked, d.httpAsked)
	}
	// Doctor is read-only: it creates nothing under home.
	if entries, _ := os.ReadDir(d.home); len(entries) != 0 {
		t.Fatalf("doctor created %d entries under home", len(entries))
	}
}

func TestContractC3DoctorHomeDirectoryFailure(t *testing.T) {
	contractC3NewDoctor(t)
	osUserHomeDirDoctor = func() (string, error) { return "", errors.New("no home here") }
	var out bytes.Buffer
	contractC3ErrorIs(t, RunDoctor(context.Background(), &out), "resolve home directory: no home here")
	contractC3Equal(t, "output", out.String(), "")
}

func TestContractC3DoctorHealthyInstalledMachine(t *testing.T) {
	d := contractC3NewDoctor(t)
	d.writeState(t, state.InstallState{InstalledAgents: []string{"claude-code", "retired-agent", "claude-code"}, InstalledBinaryVersion: AppVersion})
	claudeDir := filepath.Join(d.home, ".claude")
	registry := filepath.Join(d.home, ".claude.json")
	contractC3WriteFile(t, registry, `{"mcpServers":{"engram":{"command":"/opt/engram","args":["mcp","--tools=agent"]}}}`, 0o644)
	contractC3WriteFile(t, filepath.Join(claudeDir, "settings.json"), `{"hooks":{
		"PreToolUse":[{"hooks":[{"command":"lsh guard pre-tool"},{"command":"other-tool run"}]},{"hooks":[{"command":"lsh anything at all"}]}],
		"PostToolUse":[{"hooks":[{"command":"sh -c 'lsh skill-registry refresh --quiet'"}]}],
		"UserPromptSubmit":[{"hooks":[{"command":"lsh"},{"command":" lsh guard prompt"}]}],
		"Stop":[{"hooks":[{"command":"lsh review stop-hook"}]}],
		"SessionStart":[{"hooks":[{"command":"lsh session start"}]}],
		"SessionEnd":[{"hooks":[{"command":"lsh session end"}]}]}}`, 0o644)
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		contractC3WriteFile(t, claude.RulePath(d.home, name), "rule", 0o644)
	}
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		contractC3WriteFile(t, filepath.Join(claudeDir, "skills", name, "SKILL.md"), "skill", 0o644)
	}
	for _, name := range []string{"lsh-explore", "lsh-work", "lsh-verify"} {
		contractC3WriteFile(t, filepath.Join(claudeDir, "agents", name+".md"), "agent", 0o644)
	}
	contractC3WriteFile(t, filepath.Join(d.home, ".lsh", "scratch", "one.json"), "{}", 0o644)
	contractC3WriteFile(t, filepath.Join(d.home, ".lsh", "scratch", "two.json"), "{}", 0o644)
	contractC3WriteFile(t, filepath.Join(d.home, ".lsh", "scratch", "note.txt"), "x", 0o644)

	var probes []string
	d.stdio = func(timeout time.Duration, command string, args []string) error {
		probes = append(probes, fmt.Sprintf("%s %s %v", timeout, command, args))
		return nil
	}
	output := d.run(t)

	contractC3RequireRow(t, output, contractC3Check("[ok]", "tool:claude", "claude found at /fake/bin/claude", ""))
	// Unknown agent IDs are dropped; a repeated known ID is counted and listed twice.
	contractC3RequireRow(t, output, contractC3Check("[ok]", "state:json", "state file OK — 2 agent(s) installed: claude-code, claude-code", ""))
	contractC3RequireRow(t, output, contractC3Check("[ok]", "installed:asset_version", "installed assets match running binary version ("+AppVersion+")", ""))
	contractC3RequireRow(t, output, contractC3Check("[ok]", "engram:reachable", "engram MCP (stdio) answered the initialize handshake for persisted configuration: "+registry, ""))
	contractC3RequireRow(t, output, "\nSummary: 7 passed, 0 failed, 0 warnings\nStatus:  healthy\n")
	if !reflect.DeepEqual(probes, []string{"0s /opt/engram [mcp --tools=agent]"}) {
		t.Fatalf("stdio probes = %v", probes)
	}
	if !reflect.DeepEqual(d.probed, []string{"lsh@/fake/bin/lsh", "engram@/fake/bin/engram", "claude@/fake/bin/claude"}) {
		t.Fatalf("probed = %v", d.probed)
	}

	rules, skillNames := len(agentguidance.ClaudeGlobalRuleNames()), len(agentguidance.ClaudeGlobalSkillNames())
	status := output[strings.Index(output, "\nClaude status (informational)\n"):]
	wantPrefix := "\nClaude status (informational)\n" +
		"-----------------------------\n" +
		"  hooks PreToolUse: 2 managed\n" +
		"  hooks PostToolUse: 1 managed\n" +
		"  hooks SessionStart: 1 managed\n" +
		"  hooks SessionEnd: 1 managed\n" +
		"  missing hook: lsh guard prompt (UserPromptSubmit)\n" +
		fmt.Sprintf("  orchestrator layout: present, %d/%d rule(s), %d/%d skill(s) installed\n", rules, rules, skillNames, skillNames) +
		"  agent lsh-explore: present\n" +
		"  agent lsh-work: present\n" +
		"  agent lsh-verify: present\n" +
		"  receipt-driven development: "
	if !strings.HasPrefix(status, wantPrefix) || !strings.HasSuffix(status, "\n  session scratch ledgers: 2\n") {
		t.Fatalf("status section =\n%s\nwant prefix\n%s", status, wantPrefix)
	}

	// One rule short: the layout is incomplete.
	if err := os.Remove(claude.RulePath(d.home, agentguidance.ClaudeGlobalRuleNames()[0])); err != nil {
		t.Fatal(err)
	}
	contractC3WriteFile(t, filepath.Join(claudeDir, "settings.json"), "{broken", 0o644)
	output = d.run(t)
	contractC3RequireRow(t, output, fmt.Sprintf("  orchestrator layout: incomplete, %d/%d rule(s), %d/%d skill(s) installed\n", rules-1, rules, skillNames, skillNames))
	contractC3RequireRow(t, output, "  settings.json: unreadable (invalid character 'b' looking for beginning of object key string)\n"+
		"  missing hook: lsh guard pre-tool (PreToolUse)\n")
}

func TestContractC3DoctorToolChecks(t *testing.T) {
	d := contractC3NewDoctor(t)
	version := contractC3Version()

	// Missing tools fail; the lsh row still names the running executable.
	d.lookPath = map[string]string{}
	d.executable = "/opt/build/lsh"
	output := d.run(t)
	contractC3RequireRow(t, output, contractC3Check("[xx]", "tool:lsh", "lsh not found in PATH; invoked executable: /opt/build/lsh (version "+version+")", "Install lsh or add its directory to PATH"))
	contractC3RequireRow(t, output, contractC3Check("[xx]", "tool:engram", "engram not found in PATH", "Install engram or add its directory to PATH"))
	contractC3RequireRow(t, output, "\nSummary: 2 passed, 2 failed, 2 warnings\nStatus:  unhealthy\n")
	if len(d.probed) != 0 {
		t.Fatalf("probed missing tools: %v", d.probed)
	}

	// A different running executable is called out; an unknown one is left out.
	d.lookPath = map[string]string{"lsh": "/fake/bin/lsh", "engram": "/fake/bin/engram"}
	output = d.run(t)
	contractC3RequireRow(t, output, contractC3Check("[ok]", "tool:lsh", "lsh found at /fake/bin/lsh; invoked executable: /opt/build/lsh (version "+version+
		") -- this differs from the PATH-resolved copy above; the PATH copy's health does not describe the build actually running", ""))
	d.execErr = errors.New("unknown")
	output = d.run(t)
	contractC3RequireRow(t, output, contractC3Check("[ok]", "tool:lsh", "lsh found at /fake/bin/lsh", ""))
	d.execErr = nil

	// A failed version probe is a warning.
	d.probeErr["engram"] = errors.New("exit status 3")
	output = d.run(t)
	contractC3RequireRow(t, output, contractC3Check("[!!]", "tool:engram", "engram found at /fake/bin/engram; version probe failed: exit status 3",
		"Repair or reinstall engram at /fake/bin/engram, then run 'lsh doctor' again"))
	delete(d.probeErr, "engram")

	// Duplicates on PATH: executables only, each real file once, in PATH order; no probe runs.
	first, second, third := contractC3Dir(t), contractC3Dir(t), contractC3Dir(t)
	contractC3WriteFile(t, filepath.Join(first, "engram"), "#!/bin/sh\n", 0o755)
	contractC3WriteFile(t, filepath.Join(second, "engram"), "#!/bin/sh\n", 0o755)
	contractC3WriteFile(t, filepath.Join(third, "engram"), "not executable", 0o644)
	linked := contractC3Dir(t)
	contractC3Symlink(t, filepath.Join(first, "engram"), filepath.Join(linked, "engram"))
	if err := os.Mkdir(filepath.Join(third, "lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.pathDirs = []string{third, linked, first, second, first}
	d.lookPath["engram"] = filepath.Join(linked, "engram")
	d.probed = nil
	output = d.run(t)
	contractC3RequireRow(t, output, contractC3Check("[!!]", "tool:engram",
		"engram resolved to "+filepath.Join(linked, "engram")+" but 2 copies found in PATH: "+filepath.Join(linked, "engram")+", "+filepath.Join(second, "engram"),
		"Remove duplicate binaries; keep only one copy of engram in PATH"))
	if !reflect.DeepEqual(d.probed, []string{"lsh@/fake/bin/lsh"}) {
		t.Fatalf("probed = %v", d.probed)
	}
	if got := doctorToolCopies("engram", d.pathDirs); !reflect.DeepEqual(got, []string{filepath.Join(linked, "engram"), filepath.Join(second, "engram")}) {
		t.Fatalf("copies = %v", got)
	}
}

func TestContractC3DoctorRequiredTools(t *testing.T) {
	for _, tc := range []struct {
		agents []string
		want   []string
	}{
		{nil, []string{"lsh", "engram"}},
		{[]string{"claude-code"}, []string{"lsh", "engram", "claude"}},
		{[]string{"unknown", "claude-code", "claude-code", ""}, []string{"lsh", "engram", "claude"}},
	} {
		if got := requiredDoctorTools(tc.agents); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("requiredDoctorTools(%v) = %v, want %v", tc.agents, got, tc.want)
		}
	}
}

// contractC3FakeTool writes an executable script that records its arguments
// in <path>.args and exits with the given code.
func contractC3FakeTool(t *testing.T, path string, exit int) {
	t.Helper()
	contractC3WriteFile(t, path, fmt.Sprintf("#!/bin/sh\necho \"$*\" > \"$0.args\"\necho noise\necho more >&2\nexit %d\n", exit), 0o755)
}

func TestContractC3DoctorVersionProbeCommands(t *testing.T) {
	d := contractC3NewDoctor(t)
	bin := contractC3Dir(t)
	d.writeState(t, state.InstallState{InstalledAgents: []string{"claude-code"}})
	if err := os.Mkdir(filepath.Join(d.home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	contractC3FakeTool(t, filepath.Join(bin, "lsh"), 0)
	contractC3FakeTool(t, filepath.Join(bin, "engram"), 0)
	contractC3FakeTool(t, filepath.Join(bin, "claude"), 3)
	d.lookPath = map[string]string{"lsh": filepath.Join(bin, "lsh"), "engram": filepath.Join(bin, "engram"), "claude": filepath.Join(bin, "claude")}
	doctorToolProbeFn = probeDoctorTool

	output := d.run(t)
	contractC3Equal(t, "lsh args", contractC3ReadFile(t, filepath.Join(bin, "lsh.args")), "--version\n")
	contractC3Equal(t, "engram args", contractC3ReadFile(t, filepath.Join(bin, "engram.args")), "version\n")
	contractC3Equal(t, "claude args", contractC3ReadFile(t, filepath.Join(bin, "claude.args")), "--version\n")
	contractC3RequireRow(t, output, contractC3Check("[ok]", "tool:engram", "engram found at "+filepath.Join(bin, "engram"), ""))
	contractC3RequireRow(t, output, contractC3Check("[!!]", "tool:claude", "claude found at "+filepath.Join(bin, "claude")+"; version probe failed: exit status 3",
		"Repair or reinstall claude at "+filepath.Join(bin, "claude")+", then run 'lsh doctor' again"))
	if strings.Contains(output, "noise") || strings.Contains(output, "more") {
		t.Fatalf("probe output leaked into the report:\n%s", output)
	}

	// A tool that cannot be started, and a caller that already gave up.
	contractC3ErrorIs(t, probeDoctorTool(context.Background(), "claude", filepath.Join(bin, "absent")),
		"fork/exec "+filepath.Join(bin, "absent")+": no such file or directory")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := probeDoctorTool(cancelled, "lsh", filepath.Join(bin, "lsh")); !errors.Is(err, context.Canceled) || err.Error() != "context canceled" {
		t.Fatalf("cancelled probe: %v", err)
	}
	if doctorToolProbeTimeout != 5*time.Second {
		t.Fatalf("probe timeout = %s", doctorToolProbeTimeout)
	}
}

func TestContractC3DoctorStateChecks(t *testing.T) {
	d := contractC3NewDoctor(t)
	statePath := filepath.Join(d.home, ".lsh", "state.json")
	claudeDir := filepath.Join(d.home, ".claude")
	row := func(output string) string {
		t.Helper()
		start := strings.Index(output, "  state:json")
		if start < 0 {
			t.Fatalf("no state row in\n%s", output)
		}
		lineStart := strings.LastIndex(output[:start], "\n") + 1
		end := strings.Index(output, "installed:asset_version")
		return output[lineStart : strings.LastIndex(output[:end], "\n")+1]
	}

	contractC3WriteFile(t, statePath, "{broken", 0o644)
	got := row(d.run(t))
	if !strings.HasPrefix(got, contractC3Check("[xx]", "state:json", "failed to parse "+statePath+": ", "")[:len("  [xx]  state:json                     failed to parse "+statePath+": ")]) ||
		!strings.HasSuffix(got, "\n       Remedy: Restore a valid backup or repair "+statePath+" while preserving your installation settings, then re-run 'lsh doctor'\n") {
		t.Fatalf("malformed state row = %q", got)
	}

	// The state path is a directory: a path error, reported as an access problem.
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(statePath, 0o755); err != nil {
		t.Fatal(err)
	}
	got = row(d.run(t))
	if !strings.HasPrefix(got, "  [xx]  state:json                     failed to read "+statePath+": ") ||
		!strings.HasSuffix(got, "\n       Remedy: Inspect the file and parent directory for access or filesystem problems at "+statePath+", then re-run 'lsh doctor'; keep the existing state file\n") {
		t.Fatalf("directory state row = %q", got)
	}
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}

	doctorReadStateFn = func(string) (state.InstallState, error) {
		return state.InstallState{}, fmt.Errorf("read state: %w", os.ErrPermission)
	}
	contractC3Equal(t, "permission row", row(d.run(t)), contractC3Check("[xx]", "state:json", "failed to read "+statePath+": read state: permission denied",
		"Inspect permissions and ownership of "+statePath+" and its parent directory, then re-run 'lsh doctor'; keep the existing state file"))
	doctorReadStateFn = state.Read

	d.writeState(t, state.InstallState{InstalledAgents: []string{"retired-agent"}})
	contractC3Equal(t, "no agents row", row(d.run(t)), contractC3Check("[!!]", "state:json", "state file found at "+statePath+" with no installed agents", "Run 'lsh install' to configure agents"))

	d.writeState(t, state.InstallState{InstalledAgents: []string{"claude-code"}})
	contractC3Equal(t, "missing dir row", row(d.run(t)), contractC3Check("[!!]", "state:json", "state lists 1 agent(s) whose config dirs are missing: claude-code", "Run 'lsh sync' to restore missing config files"))

	contractC3Symlink(t, filepath.Join(d.home, "gone"), claudeDir)
	contractC3Equal(t, "dangling row", row(d.run(t)), contractC3Check("[!!]", "state:json",
		"state lists 1 agent(s) whose managed config paths are dangling symlinks: "+claudeDir+"; inspect or repair these paths manually, then re-run 'lsh doctor'", ""))

	// A symlink that resolves, and even a plain file, count as present.
	if err := os.Mkdir(filepath.Join(d.home, "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	contractC3Equal(t, "resolving symlink row", row(d.run(t)), contractC3Check("[ok]", "state:json", "state file OK — 1 agent(s) installed: claude-code", ""))
	if err := os.Remove(claudeDir); err != nil {
		t.Fatal(err)
	}
	contractC3WriteFile(t, claudeDir, "a file", 0o644)
	contractC3Equal(t, "file row", row(d.run(t)), contractC3Check("[ok]", "state:json", "state file OK — 1 agent(s) installed: claude-code", ""))
}

func TestContractC3DoctorAssetVersionCheck(t *testing.T) {
	d := contractC3NewDoctor(t)
	check := func() string {
		t.Helper()
		output := d.run(t)
		start := strings.Index(output, "installed:asset_version")
		lineStart := strings.LastIndex(output[:start], "\n") + 1
		return output[lineStart : lineStart+strings.Index(output[lineStart:], "\n")+1]
	}

	d.writeState(t, state.InstallState{InstalledAgents: []string{"claude-code"}})
	contractC3Equal(t, "no version", check(), contractC3Check("[ok]", "installed:asset_version", "no installed binary version recorded in state file — check skipped", ""))

	d.writeState(t, state.InstallState{InstalledAgents: []string{"claude-code"}, InstalledBinaryVersion: "0.0.1-old"})
	prefix := "installed assets were configured by lsh 0.0.1-old, but running binary is " + AppVersion + " — "
	contractC3Equal(t, "skew", check(), contractC3Check("[!!]", "installed:asset_version", prefix+"run `/fake/bin/lsh sync` to update installed assets", ""))

	d.executable = "/opt/my build/lsh"
	contractC3Equal(t, "quoted and different", check(), contractC3Check("[!!]", "installed:asset_version",
		prefix+"run `'/opt/my build/lsh' sync` to update installed assets; lsh on PATH resolves to /fake/bin/lsh, which differs from the running executable; use the invoked path above", ""))

	delete(d.lookPath, "lsh")
	contractC3Equal(t, "lsh not on PATH", check(), contractC3Check("[!!]", "installed:asset_version", prefix+"run `'/opt/my build/lsh' sync` to update installed assets", ""))

	const undetermined = "cannot determine the absolute invoked executable path; run sync using the absolute path of this running build to update installed assets"
	d.executable = "lsh"
	contractC3Equal(t, "relative executable", check(), contractC3Check("[!!]", "installed:asset_version", prefix+undetermined, ""))
	d.executable, d.execErr = "/fake/bin/lsh", errors.New("unknown")
	contractC3Equal(t, "unknown executable", check(), contractC3Check("[!!]", "installed:asset_version", prefix+undetermined, ""))
}

func TestContractC3DoctorEngramChecks(t *testing.T) {
	d := contractC3NewDoctor(t)
	d.writeState(t, state.InstallState{InstalledAgents: []string{"claude-code"}})
	registry := filepath.Join(d.home, ".claude.json")
	check := func() string {
		t.Helper()
		output := d.run(t)
		start := strings.Index(output, "engram:reachable")
		lineStart := strings.LastIndex(output[:start], "\n") + 1
		end := strings.Index(output, "disk:space")
		return output[lineStart : strings.LastIndex(output[:end], "\n")+1]
	}

	contractC3WriteFile(t, registry, `{"mcpServers":{"engram":{"command":"engram","args":["mcp"]}}}`, 0o644)
	d.stdio = func(time.Duration, string, []string) error { return engram.ErrNotInstalled }
	contractC3Equal(t, "not installed", check(), contractC3Check("[!!]", "engram:reachable",
		"engram MCP not probed: persisted command in "+registry+" is not found on PATH (see the tool:engram check)", ""))

	d.stdio = func(time.Duration, string, []string) error { return fmt.Errorf("probe: %w", context.DeadlineExceeded) }
	contractC3Equal(t, "deadline", check(), contractC3Check("[xx]", "engram:reachable",
		"engram MCP (stdio) did not answer within "+engram.StdioProbeDeadline(0).String()+" for persisted configuration "+registry,
		"Raise the Engram MCP server's timeout in "+registry+" if the store is simply slow to start, or check whether the process is hanging"))

	d.stdio = func(time.Duration, string, []string) error { return errors.New("bad handshake") }
	contractC3Equal(t, "handshake", check(), contractC3Check("[xx]", "engram:reachable",
		"engram MCP (stdio) initialize handshake failed for persisted configuration "+registry+": bad handshake",
		"Check the Engram MCP command and arguments in "+registry))

	contractC3WriteFile(t, registry, `{"mcpServers":{"engram":`, 0o644)
	got := check()
	if !strings.HasPrefix(got, "  [xx]  engram:reachable               engram MCP persisted configuration is invalid: parse persisted engram MCP configuration ") ||
		!strings.HasSuffix(got, "\n       Remedy: Repair the persisted Engram MCP configuration, then run 'lsh sync'\n") {
		t.Fatalf("invalid configuration row = %q", got)
	}

	// ENGRAM_BASE_URL selects the HTTP probe and nothing else is consulted.
	d.stdio = nil
	t.Setenv("ENGRAM_BASE_URL", "  http://127.0.0.1:7437//  ")
	contractC3Equal(t, "http ok", check(), contractC3Check("[ok]", "engram:reachable", "engram health endpoint OK at http://127.0.0.1:7437/health (HTTP 200)", ""))
	d.httpStatus = 503
	contractC3Equal(t, "http status", check(), contractC3Check("[!!]", "engram:reachable", "engram health endpoint http://127.0.0.1:7437/health returned HTTP 503", "Check engram logs for errors"))
	d.httpStatus = 199
	if !strings.Contains(check(), "returned HTTP 199") {
		t.Fatal("199 must warn")
	}
	d.httpStatus = 299
	if !strings.Contains(check(), "(HTTP 299)") {
		t.Fatal("299 must pass")
	}
	d.httpErr = errors.New("connection refused")
	contractC3Equal(t, "http error", check(), contractC3Check("[xx]", "engram:reachable",
		"engram health endpoint unreachable at http://127.0.0.1:7437/health (from ENGRAM_BASE_URL): connection refused", "Start 'engram serve' or fix ENGRAM_BASE_URL"))
	for _, asked := range d.httpAsked {
		if asked != "http://127.0.0.1:7437/health 3s" {
			t.Fatalf("http asked %q", asked)
		}
	}
	if len(d.httpAsked) != 5 {
		t.Fatalf("http probes = %d", len(d.httpAsked))
	}
}

func TestContractC3DoctorDiskChecks(t *testing.T) {
	d := contractC3NewDoctor(t)
	dir := filepath.Join(d.home, ".lsh")
	check := func() string {
		t.Helper()
		output := d.run(t)
		start := strings.Index(output, "disk:space")
		lineStart := strings.LastIndex(output[:start], "\n") + 1
		end := strings.Index(output, "\nSummary:")
		return output[lineStart:end]
	}
	for _, tc := range []struct {
		free int64
		want string
	}{
		{100 << 20, contractC3Check("[ok]", "disk:space", "100 MB free on "+dir+" filesystem", "")},
		{100<<20 - 1, contractC3Check("[!!]", "disk:space", "low disk space: 99 MB free on "+dir+" filesystem", "Consider freeing disk space")},
		{10 << 20, contractC3Check("[!!]", "disk:space", "low disk space: 10 MB free on "+dir+" filesystem", "Consider freeing disk space")},
		{10<<20 - 1, contractC3Check("[xx]", "disk:space", "critically low disk space: 9 MB free on "+dir+" filesystem", "Free up disk space before running install or sync operations")},
		{0, contractC3Check("[xx]", "disk:space", "critically low disk space: 0 MB free on "+dir+" filesystem", "Free up disk space before running install or sync operations")},
	} {
		d.free = tc.free
		contractC3Equal(t, fmt.Sprint(tc.free), check(), tc.want)
	}
	d.freeErr = errors.New("statfs failed")
	contractC3Equal(t, "error", check(), contractC3Check("[!!]", "disk:space", "could not determine free disk space for "+dir+": statfs failed", ""))
}

func TestContractC3DoctorReportRendering(t *testing.T) {
	var out bytes.Buffer
	renderDoctorReport(&out, DoctorReport{})
	contractC3Equal(t, "empty report", out.String(),
		"lsh doctor — system health check\n=======================================\n\n\nSummary: 0 passed, 0 failed, 0 warnings\nStatus:  healthy\n")

	out.Reset()
	renderDoctorReport(&out, DoctorReport{Checks: []CheckResult{
		{Name: "a", Status: CheckStatusPass, Detail: "fine"},
		{Name: "a-check-name-longer-than-thirty-characters", Status: CheckStatusFail, Detail: "bad", Remedy: doctor.NewRemedy(doctor.RemedySync, "fix it")},
		{Name: "odd", Status: CheckStatus("mystery"), Detail: "?"},
	}})
	contractC3Equal(t, "report", out.String(),
		"lsh doctor — system health check\n=======================================\n\n"+
			"  [ok]  a                              fine\n"+
			"  [xx]  a-check-name-longer-than-thirty-characters bad\n"+
			"       Remedy: fix it\n"+
			"  [??]  odd                            ?\n"+
			"\nSummary: 1 passed, 1 failed, 0 warnings\nStatus:  unhealthy\n")
	if CheckStatusPass != doctor.StatusPass || CheckStatusWarn != doctor.StatusWarn || CheckStatusFail != doctor.StatusFail {
		t.Fatal("status aliases diverged from internal/doctor")
	}
}

// ─── codegraph ──────────────────────────────────────────────────────────────

const contractC3CodeGraphHelp = `lsh codegraph — Initialize a project's CodeGraph index

USAGE
  lsh codegraph init --cwd <project-root>

OPTIONS
  --cwd <project-root>  Existing Git project directory (required for initialization)
  --help, -h            Show this help without initializing an index

Running 'lsh codegraph' or 'lsh codegraph init' without arguments shows this help.
Only 'init --cwd <project-root>' is supported; other CodeGraph commands are not forwarded.
Initialization adds .codegraph/ to the worktree's local Git exclude file (never .gitignore)
so the index stays out of git status; a failure there is reported and initialization continues.
`

type contractC3CodeGraph struct {
	root     string
	exclude  string
	gitLog   string
	initArgs [][]string
	initErr  error
	topLevel func(path string) (string, error)
	warnings bytes.Buffer
}

// contractC3NewCodeGraph prepares a project directory, stubs the indexer and
// the root lookups, and puts a stand-in git on PATH that answers the exclude
// query from CONTRACT_C3_GIT_OUT.
func contractC3NewCodeGraph(t *testing.T) *contractC3CodeGraph {
	t.Helper()
	bin := contractC3Dir(t)
	c := &contractC3CodeGraph{root: contractC3Dir(t), gitLog: filepath.Join(bin, "git.log")}
	c.exclude = filepath.Join(c.root, ".git", "info", "exclude")
	c.topLevel = func(path string) (string, error) { return path + "\n", nil }
	contractC3WriteFile(t, filepath.Join(bin, "git"),
		"#!/bin/sh\necho \"$*\" >> \"$CONTRACT_C3_GIT_LOG\"\nif [ -n \"$CONTRACT_C3_GIT_EXIT\" ]; then exit \"$CONTRACT_C3_GIT_EXIT\"; fi\nprintf '%s\\n' \"$CONTRACT_C3_GIT_OUT\"\n", 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("CONTRACT_C3_GIT_LOG", c.gitLog)
	t.Setenv("CONTRACT_C3_GIT_EXIT", "")
	t.Setenv("CONTRACT_C3_GIT_OUT", "true\n"+c.root+"\n.git/info/exclude")

	originalTop, originalInit, originalHome, originalTemp, originalWarnings := codeGraphGitTopLevel, codeGraphInit, codeGraphUserHomeDir, codeGraphTempDir, codeGraphWarnings
	t.Cleanup(func() {
		codeGraphGitTopLevel, codeGraphInit, codeGraphUserHomeDir, codeGraphTempDir, codeGraphWarnings = originalTop, originalInit, originalHome, originalTemp, originalWarnings
	})
	restricted := contractC3Dir(t)
	codeGraphGitTopLevel = func(path string) (string, error) { return c.topLevel(path) }
	codeGraphInit = func(name string, args ...string) error {
		c.initArgs = append(c.initArgs, append([]string{name}, args...))
		return c.initErr
	}
	codeGraphUserHomeDir = func() (string, error) { return filepath.Join(restricted, "home"), nil }
	codeGraphTempDir = func() string { return filepath.Join(restricted, "tmp") }
	codeGraphWarnings = io.Writer(&c.warnings)
	return c
}

func (c *contractC3CodeGraph) run(args ...string) (string, error) {
	var out bytes.Buffer
	err := RunCodeGraph(args, &out)
	return out.String(), err
}

func TestContractC3CodeGraphHelpAndUsage(t *testing.T) {
	c := contractC3NewCodeGraph(t)
	for _, args := range [][]string{nil, {"init"}, {"--help"}, {"-h"}, {"init", "--help"}, {"init", "-h"}} {
		stdout, err := c.run(args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		contractC3Equal(t, fmt.Sprint(args), stdout, contractC3CodeGraphHelp)
	}
	for _, args := range [][]string{
		{"status"}, {"help"}, {"init", "--cwd"}, {"init", "--cwd", ""}, {"init", "--cwd", " \t"}, {"init", "--cwd", c.root, "extra"},
		{"init", "--root", c.root}, {"--cwd", c.root, "init"}, {"init", "--cwd=" + c.root}, {"init", "--help", "x"}, {"sync", "--cwd", c.root},
	} {
		stdout, err := c.run(args...)
		contractC3ErrorIs(t, err, "usage: lsh codegraph init --cwd <project-root>")
		contractC3Equal(t, fmt.Sprint(args), stdout, "")
	}
	if len(c.initArgs) != 0 || c.warnings.Len() != 0 {
		t.Fatalf("init calls %v, warnings %q", c.initArgs, c.warnings.String())
	}
	if _, err := os.Stat(c.gitLog); !os.IsNotExist(err) {
		t.Fatal("git ran for help or usage")
	}
}

func TestContractC3CodeGraphInitializesAndExcludesIndex(t *testing.T) {
	c := contractC3NewCodeGraph(t)
	link := filepath.Join(contractC3Dir(t), "link")
	contractC3Symlink(t, c.root, link)

	stdout, err := c.run("init", "--cwd", link)
	if err != nil {
		t.Fatal(err)
	}
	contractC3Equal(t, "stdout", stdout, "CodeGraph initialized: "+c.root+"\n")
	if !reflect.DeepEqual(c.initArgs, [][]string{{"codegraph", "init", c.root}}) {
		t.Fatalf("init calls = %v", c.initArgs)
	}
	contractC3Equal(t, "git calls", contractC3ReadFile(t, c.gitLog), "-C "+c.root+" rev-parse --is-inside-work-tree --show-toplevel --git-path info/exclude\n")
	contractC3Equal(t, "exclude", contractC3ReadFile(t, c.exclude), ".codegraph/\n")
	if info, _ := os.Stat(c.exclude); info.Mode().Perm()&^0o644 != 0 {
		t.Fatalf("exclude mode = %v", info.Mode())
	}
	contractC3Equal(t, "warnings", c.warnings.String(), "")

	// Idempotent: a second run appends nothing.
	if _, err := c.run("init", "--cwd", c.root); err != nil {
		t.Fatal(err)
	}
	contractC3Equal(t, "exclude after rerun", contractC3ReadFile(t, c.exclude), ".codegraph/\n")

	// An existing file is appended to, with a separating newline when it lacks one.
	contractC3WriteFile(t, c.exclude, "# mine\n*.log", 0o600)
	if _, err := c.run("init", "--cwd", c.root); err != nil {
		t.Fatal(err)
	}
	contractC3Equal(t, "appended", contractC3ReadFile(t, c.exclude), "# mine\n*.log\n.codegraph/\n")
	if info, _ := os.Stat(c.exclude); info.Mode().Perm() != 0o600 {
		t.Fatalf("existing exclude mode changed to %v", info.Mode())
	}

	// Any of the four spellings already excludes the index.
	for _, existing := range []string{".codegraph", "  .codegraph/  ", "/.codegraph\r", "x\n/.codegraph/\ny"} {
		contractC3WriteFile(t, c.exclude, existing, 0o644)
		if _, err := c.run("init", "--cwd", c.root); err != nil {
			t.Fatal(err)
		}
		contractC3Equal(t, "kept "+existing, contractC3ReadFile(t, c.exclude), existing)
	}
	contractC3WriteFile(t, c.exclude, "#.codegraph/\n.codegraph/sub\n", 0o644)
	if _, err := c.run("init", "--cwd", c.root); err != nil {
		t.Fatal(err)
	}
	contractC3Equal(t, "near misses", contractC3ReadFile(t, c.exclude), "#.codegraph/\n.codegraph/sub\n.codegraph/\n")

	// An absolute exclude path from git is used as given.
	elsewhere := filepath.Join(contractC3Dir(t), "gitdir", "info", "exclude")
	t.Setenv("CONTRACT_C3_GIT_OUT", "true\n"+c.root+"\n"+elsewhere)
	if _, err := c.run("init", "--cwd", c.root); err != nil {
		t.Fatal(err)
	}
	contractC3Equal(t, "absolute exclude", contractC3ReadFile(t, elsewhere), ".codegraph/\n")
}

func TestContractC3CodeGraphExcludeFailuresAreWarnings(t *testing.T) {
	c := contractC3NewCodeGraph(t)
	const prefix = "WARNING: could not exclude .codegraph/ from git locally: "
	for _, tc := range []struct {
		name, exit, out, want string
	}{
		{"git fails", "128", "", "resolve git exclude file: exit status 128"},
		{"not a work tree", "", "false\n" + c.root + "\n.git/info/exclude", fmt.Sprintf("%q is not a git work tree", c.root)},
		{"short answer", "", "true\n" + c.root, fmt.Sprintf("%q is not a git work tree", c.root)},
		{"enclosing repository", "", "true\n" + filepath.Dir(c.root) + "\n.git/info/exclude", fmt.Sprintf("%q is not the git work tree root", c.root)},
		{"unresolvable top level", "", "true\n" + filepath.Join(c.root, "missing") + "\n.git/info/exclude", fmt.Sprintf("%q is not the git work tree root", c.root)},
	} {
		c.warnings.Reset()
		c.initArgs = nil
		t.Setenv("CONTRACT_C3_GIT_EXIT", tc.exit)
		t.Setenv("CONTRACT_C3_GIT_OUT", tc.out)
		stdout, err := c.run("init", "--cwd", c.root)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		contractC3Equal(t, tc.name+" stdout", stdout, "CodeGraph initialized: "+c.root+"\n")
		contractC3Equal(t, tc.name+" warning", c.warnings.String(), prefix+tc.want+"\n")
		if len(c.initArgs) != 1 {
			t.Fatalf("%s: init calls = %v", tc.name, c.initArgs)
		}
		if _, err := os.Stat(filepath.Join(c.root, ".git")); !os.IsNotExist(err) {
			t.Fatalf("%s: exclude file written", tc.name)
		}
	}
}

func TestContractC3CodeGraphRefusesUnsafeRoots(t *testing.T) {
	c := contractC3NewCodeGraph(t)
	sub := filepath.Join(c.root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	unsafe := func(candidate string) string { return fmt.Sprintf("unsafe CodeGraph root %q", candidate) }

	missing := filepath.Join(c.root, "missing")
	_, err := c.run("init", "--cwd", missing)
	contractC3ErrorIs(t, err, fmt.Sprintf("resolve CodeGraph root %q: lstat %s: no such file or directory", missing, missing))

	_, err = c.run("init", "--cwd", "/")
	contractC3ErrorIs(t, err, unsafe("/"))

	// The home directory itself, and anything at or below the temp directory.
	codeGraphUserHomeDir = func() (string, error) { return c.root, nil }
	_, err = c.run("init", "--cwd", c.root)
	contractC3ErrorIs(t, err, unsafe(c.root))
	codeGraphUserHomeDir = func() (string, error) { return filepath.Dir(c.root), nil }
	codeGraphTempDir = func() string { return c.root }
	for _, candidate := range []string{c.root, sub} {
		_, err = c.run("init", "--cwd", candidate)
		contractC3ErrorIs(t, err, unsafe(candidate))
	}
	// Projects below the home directory are fine, and an unknown home restricts nothing.
	codeGraphTempDir = func() string { return "" }
	if _, err = c.run("init", "--cwd", c.root); err != nil {
		t.Fatal(err)
	}
	codeGraphUserHomeDir = func() (string, error) { return "", errors.New("no home") }
	if _, err = c.run("init", "--cwd", c.root); err != nil {
		t.Fatal(err)
	}
	c.initArgs = nil

	// Not a project, or not the project root.
	c.topLevel = func(string) (string, error) { return "", errors.New("exit status 128") }
	_, err = c.run("init", "--cwd", c.root)
	contractC3ErrorIs(t, err, fmt.Sprintf("CodeGraph root %q is not a recognized project: exit status 128", c.root))
	c.topLevel = func(string) (string, error) { return c.root, nil }
	_, err = c.run("init", "--cwd", sub)
	contractC3ErrorIs(t, err, unsafe(sub))
	c.topLevel = func(string) (string, error) { return filepath.Join(c.root, "vanished"), nil }
	_, err = c.run("init", "--cwd", c.root)
	contractC3ErrorIs(t, err, fmt.Sprintf("resolve project root %q: lstat %s: no such file or directory", filepath.Join(c.root, "vanished"), filepath.Join(c.root, "vanished")))

	if len(c.initArgs) != 0 || c.warnings.Len() != 0 {
		t.Fatalf("init calls %v, warnings %q", c.initArgs, c.warnings.String())
	}
	if _, err := os.Stat(c.gitLog); err == nil && strings.Count(contractC3ReadFile(t, c.gitLog), "\n") != 2 {
		t.Fatalf("git ran for refused roots: %q", contractC3ReadFile(t, c.gitLog))
	}

	// A failing indexer is an error; nothing is excluded and nothing is printed.
	c.topLevel = func(path string) (string, error) { return path, nil }
	c.initErr = errors.New("exit status 1")
	if err := os.RemoveAll(filepath.Join(c.root, ".git")); err != nil {
		t.Fatal(err)
	}
	stdout, err := c.run("init", "--cwd", c.root)
	contractC3ErrorIs(t, err, fmt.Sprintf("initialize CodeGraph at %q: exit status 1", c.root))
	contractC3Equal(t, "stdout", stdout, "")
	if _, err := os.Stat(filepath.Join(c.root, ".git")); !os.IsNotExist(err) {
		t.Fatal("exclude file written after a failed initialization")
	}
}
