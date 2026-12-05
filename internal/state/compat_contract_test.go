package state_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// The compatibility corpus lives in testdata/compat:
//
//	state/     install-state documents (state.json)
//	manifest/  managed-assets manifests (managed-assets.manifest.json)
//	journal/   managed-assets journals (managed-assets.journal)
//
// TestCompatGolden loads every fixture through the public API and renders
// what was read, plus the exact bytes the writer produces from it, into
// testdata/compat.golden.
//
// -update-state-golden rewrites the golden from the implementation under
// test. -update-state-compat-fixtures rewrites the writer-produced fixtures
// (the files named current_*). Both flags record the behavior of whatever
// code is compiled in, so they are only for a deliberate format change;
// a rewrite of the package must pass with the committed files untouched.
var (
	updateStateGolden   = flag.Bool("update-state-golden", false, "rewrite internal/state/testdata/compat.golden")
	updateStateFixtures = flag.Bool("update-state-compat-fixtures", false, "rewrite the writer-produced fixtures under internal/state/testdata/compat")
)

const compatDir = "testdata/compat"

// isolateHome points HOME at a fresh temp directory and clears LSH_HOME, so
// no call in this file can reach the real home directory.
func isolateHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv(state.HomeEnv, "")
	return home
}

func compatFixtures(t *testing.T, kind string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(compatDir, kind))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatalf("no %s fixtures", kind)
	}
	return names
}

func quoteList[T ~string](values []T) string {
	if values == nil {
		return "nil"
	}
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", string(v))
	}
	return "[" + strings.Join(quoted, " ") + "]"
}

func renderTime(t *time.Time) string {
	if t == nil {
		return "nil"
	}
	return t.Format(time.RFC3339Nano)
}

func renderStringMap(m map[string]string) string {
	if m == nil {
		return "nil"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%q=%q", k, m[k])
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func renderPhaseMap(m map[string]state.ClaudePhaseAssignmentState) string {
	if m == nil {
		return "nil"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%q={model:%q effort:%q}", k, m[k].Model, m[k].Effort)
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func renderInstallState(b *strings.Builder, s state.InstallState) {
	fmt.Fprintf(b, "  InstalledAgents: %s\n", quoteList(s.InstalledAgents))
	fmt.Fprintf(b, "  InstalledBinaryVersion: %q\n", s.InstalledBinaryVersion)
	fmt.Fprintf(b, "  ManagedAssetDigest: %q\n", s.ManagedAssetDigest)
	fmt.Fprintf(b, "  SelectionConfigured: %t\n", s.SelectionConfigured)
	fmt.Fprintf(b, "  Components: %s\n", quoteList(s.Components))
	fmt.Fprintf(b, "  Skills: %s\n", quoteList(s.Skills))
	fmt.Fprintf(b, "  Preset: %q\n", string(s.Preset))
	fmt.Fprintf(b, "  SDDMode: %q\n", string(s.SDDMode))
	fmt.Fprintf(b, "  StrictTDD: %t\n", s.StrictTDD)
	fmt.Fprintf(b, "  CommunityTools: %s\n", quoteList(s.CommunityTools))
	fmt.Fprintf(b, "  CommunityToolsConfigured: %t\n", s.CommunityToolsConfigured)
	fmt.Fprintf(b, "  ClaudeModelAssignments: %s\n", renderStringMap(s.ClaudeModelAssignments))
	fmt.Fprintf(b, "  ClaudePhaseAssignments: %s\n", renderPhaseMap(s.ClaudePhaseAssignments))
	fmt.Fprintf(b, "  Persona: %q\n", s.Persona)
	fmt.Fprintf(b, "  PersonaPresent: %t\n", s.PersonaPresent)
	fmt.Fprintf(b, "  LastUpdateCheck: %s\n", renderTime(s.LastUpdateCheck))
	fmt.Fprintf(b, "  PendingSync: %t\n", s.PendingSync)
	fmt.Fprintf(b, "  RDDMode: %q\n", s.RDDMode)
	fmt.Fprintf(b, "  OrchestratorMode: %q\n", s.OrchestratorMode)
	fmt.Fprintf(b, "  RDDModeRecordedAt: %s\n", renderTime(s.RDDModeRecordedAt))
	fmt.Fprintf(b, "  LastSyncedAt: %s\n", renderTime(s.LastSyncedAt))
	fmt.Fprintf(b, "  EffectiveOrchestratorMode(): %q\n", s.EffectiveOrchestratorMode())
	selection := model.Selection{Components: []model.ComponentID{"untouched"}, Skills: []model.SkillID{"untouched"}, Preset: "untouched", SDDMode: "untouched", StrictTDD: true}
	s.RestoreSelection(&selection)
	fmt.Fprintf(b, "  RestoreSelection(): components=%s skills=%s preset=%q sdd_mode=%q strict_tdd=%t\n",
		quoteList(selection.Components), quoteList(selection.Skills), string(selection.Preset), string(selection.SDDMode), selection.StrictTDD)
}

// renderDecodeError keeps package-owned messages verbatim and reduces
// encoding/json and time errors to their kind, so the golden does not pin
// standard-library wording or the names of unexported types.
func renderDecodeError(err error) string {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var timeErr *time.ParseError
	switch {
	case errors.As(err, &syntaxErr):
		return "json syntax error"
	case errors.As(err, &typeErr):
		return fmt.Sprintf("json type error: field=%q value=%s", typeErr.Field, typeErr.Value)
	case errors.As(err, &timeErr):
		return "time parse error"
	case errors.Is(err, os.ErrNotExist):
		return "not exist"
	default:
		return err.Error()
	}
}

func indentBytes(data []byte) string {
	if len(data) == 0 {
		return "    <empty>\n"
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" {
			continue
		}
		b.WriteString("    |")
		b.WriteString(strings.TrimSuffix(line, "\n"))
		if strings.HasSuffix(line, "\n") {
			b.WriteString("\n")
		} else {
			b.WriteString("<no newline>\n")
		}
	}
	return b.String()
}

func placeFixture(t *testing.T, kind, name, dest string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(compatDir, kind, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func renderStateFixtures(t *testing.T, b *strings.Builder) {
	for _, name := range compatFixtures(t, "state") {
		home := isolateHome(t)
		placeFixture(t, "state", name, state.Path(home))
		fmt.Fprintf(b, "== state/%s\n", name)
		got, err := state.Read(home)
		if err != nil {
			fmt.Fprintf(b, "Read: error: %s\n\n", renderDecodeError(err))
			continue
		}
		b.WriteString("Read:\n")
		renderInstallState(b, got)

		// Bytes a fresh write of the decoded value produces.
		fresh := isolateHome(t)
		if err := state.Write(fresh, got); err != nil {
			t.Fatalf("%s: Write to fresh home: %v", name, err)
		}
		written, err := os.ReadFile(state.Path(fresh))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("Write (fresh home):\n")
		b.WriteString(indentBytes(written))

		// Reading the rewritten file must be stable from then on.
		again, err := state.Read(fresh)
		if err != nil {
			t.Fatalf("%s: re-read: %v", name, err)
		}
		second := isolateHome(t)
		if err := state.Write(second, again); err != nil {
			t.Fatal(err)
		}
		rewritten, err := os.ReadFile(state.Path(second))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(b, "Second write identical: %t\n\n", bytes.Equal(written, rewritten))
	}
}

func renderManifest(b *strings.Builder, m state.Manifest) {
	fmt.Fprintf(b, "  Schema: %q\n", m.Schema)
	fmt.Fprintf(b, "  Producer: binary_version=%q commit=%q\n", m.Producer.BinaryVersion, m.Producer.Commit)
	fmt.Fprintf(b, "  Bundle: algo=%q digest=%q\n", m.Bundle.Algo, m.Bundle.Digest)
	if m.Resources == nil {
		b.WriteString("  Resources: nil\n")
	} else {
		fmt.Fprintf(b, "  Resources: %d\n", len(m.Resources))
	}
	for i, r := range m.Resources {
		fmt.Fprintf(b, "    [%d] id=%q adapter=%q target=%q desired=%q observed=%q extent={kind:%q marker_id:%q start:%d end:%d ownership:%q}\n",
			i, r.ID, r.Adapter, r.Target, r.Desired, r.Observed,
			string(r.OwnedExtent.Kind), r.OwnedExtent.MarkerID, r.OwnedExtent.Start, r.OwnedExtent.End, string(r.OwnedExtent.Ownership))
	}
	fmt.Fprintf(b, "  ComputeBundleDigest(): %s\n", state.ComputeBundleDigest(m))
}

func renderManifestFixtures(t *testing.T, b *strings.Builder) {
	for _, name := range compatFixtures(t, "manifest") {
		home := isolateHome(t)
		placeFixture(t, "manifest", name, state.ManifestPath(home))
		fmt.Fprintf(b, "== manifest/%s\n", name)
		got, err := state.ReadManifest(home)
		if err != nil {
			fmt.Fprintf(b, "ReadManifest: error: %s\n\n", renderDecodeError(err))
			continue
		}
		b.WriteString("ReadManifest:\n")
		renderManifest(b, got)
		fresh := isolateHome(t)
		if err := state.WriteManifestAtomic(fresh, got); err != nil {
			t.Fatalf("%s: WriteManifestAtomic: %v", name, err)
		}
		written, err := os.ReadFile(state.ManifestPath(fresh))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("WriteManifestAtomic (fresh home):\n")
		b.WriteString(indentBytes(written))
		b.WriteString("\n")
	}
}

func renderJournalFixtures(t *testing.T, b *strings.Builder) {
	for _, name := range compatFixtures(t, "journal") {
		home := isolateHome(t)
		placeFixture(t, "journal", name, state.JournalPath(home))
		fmt.Fprintf(b, "== journal/%s\n", name)
		entries, err := state.ReadJournal(home)
		if err != nil {
			fmt.Fprintf(b, "ReadJournal: error: %s\n\n", err)
			continue
		}
		if entries == nil {
			b.WriteString("ReadJournal: nil\n\n")
			continue
		}
		fmt.Fprintf(b, "ReadJournal: %d entries\n", len(entries))
		for i, e := range entries {
			fmt.Fprintf(b, "  [%d] ts=%q op=%q run_id=%q resource=%q\n", i, e.TS, e.Op, e.RunID, e.Resource)
		}
		b.WriteString("\n")
	}
}

func TestCompatGolden(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Generated by `go test ./internal/state -run TestCompatGolden -update-state-golden`.\n")
	b.WriteString("# What the public API reads from every fixture in testdata/compat and what it writes back.\n\n")
	renderStateFixtures(t, &b)
	renderManifestFixtures(t, &b)
	renderJournalFixtures(t, &b)

	goldenPath := filepath.Join(compatDir + ".golden")
	if *updateStateGolden {
		if err := os.WriteFile(goldenPath, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != string(want) {
		t.Fatalf("compatibility rendering differs from %s (first difference at %s)\n--- got ---\n%s", goldenPath, firstDifference(got, string(want)), got)
	}
}

func firstDifference(got, want string) string {
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
		if gotLines[i] != wantLines[i] {
			return fmt.Sprintf("line %d: got %q, want %q", i+1, gotLines[i], wantLines[i])
		}
	}
	return fmt.Sprintf("line count: got %d, want %d", len(gotLines), len(wantLines))
}

// currentStates are the values whose serialized form is frozen in the
// current_* fixtures.
func currentStates() map[string]state.InstallState {
	lastUpdateCheck := time.Date(2026, 8, 12, 9, 30, 0, 0, time.UTC)
	recordedAt := time.Date(2026, 8, 12, 9, 0, 0, 123456789, time.UTC)
	lastSynced := time.Date(2026, 8, 13, 18, 45, 10, 0, time.FixedZone("", -3*60*60))
	return map[string]state.InstallState{
		"current_full.json": {
			InstalledAgents:          []string{"claude-code"},
			InstalledBinaryVersion:   "5.1.0",
			ManagedAssetDigest:       "sha256:0123456789abcdef",
			SelectionConfigured:      true,
			Components:               []model.ComponentID{model.ComponentEngram, model.ComponentSkills, model.ComponentPermission, model.ComponentPersona},
			Skills:                   []model.SkillID{model.SkillWorkUnitCommits},
			Preset:                   model.PresetID("custom"),
			SDDMode:                  model.SDDModeMulti,
			StrictTDD:                true,
			CommunityTools:           []string{"codegraph"},
			CommunityToolsConfigured: true,
			ClaudeModelAssignments:   map[string]string{"sdd-explore": "sonnet", "default": "opus"},
			ClaudePhaseAssignments: map[string]state.ClaudePhaseAssignmentState{
				"lsh-work":    {Model: "opus", Effort: "max"},
				"lsh-explore": {Model: "haiku"},
			},
			Persona:           "neutral",
			PersonaPresent:    true,
			LastUpdateCheck:   &lastUpdateCheck,
			PendingSync:       true,
			RDDMode:           "off",
			OrchestratorMode:  state.OrchestratorModeFullDelegation,
			RDDModeRecordedAt: &recordedAt,
			LastSyncedAt:      &lastSynced,
		},
		"current_zero.json":         {},
		"current_empty_agents.json": {InstalledAgents: []string{}},
		"current_html_escaping.json": {
			InstalledAgents:    []string{"claude-code"},
			ManagedAssetDigest: "a<b>&c" + string(rune(0x2028)) + "d\te\"f\\g é",
		},
	}
}

func currentManifest() state.Manifest {
	return state.Manifest{
		Schema:   state.ManifestSchema,
		Producer: state.Producer{BinaryVersion: "5.1.0", Commit: "fec106184"},
		Resources: []state.ManifestResource{
			{
				ID: "claude:rules/lsh-odd.md", Adapter: "claude-code", Target: "~/.claude/rules/lsh-odd.md",
				OwnedExtent: state.OwnedExtent{Kind: state.ExtentFull, Ownership: state.OwnershipManaged},
				Desired:     "sha256:aaaa", Observed: "sha256:aaaa",
			},
			{
				ID: "claude:CLAUDE.md#engram", Adapter: "claude-code", Target: "~/.claude/CLAUDE.md",
				OwnedExtent: state.OwnedExtent{Kind: state.ExtentMarkerBlock, MarkerID: "engram-protocol", Start: 12, End: 480, Ownership: state.OwnershipManaged},
				Desired:     "sha256:bbbb",
			},
			{
				ID: "claude:settings.json", Adapter: "claude-code", Target: "~/.claude/settings.json",
				OwnedExtent: state.OwnedExtent{Kind: state.ExtentFull, Ownership: state.OwnershipUser},
				Desired:     "sha256:cccc", Observed: "sha256:dddd",
			},
		},
	}.WithBundleDigest()
}

var journalTimestamp = regexp.MustCompile(`"ts":"[^"]*"`)

// TestCompatCurrentFixturesMatchWriter freezes the bytes the writers emit:
// each current_* fixture must be exactly what the writer produces from the
// value above. Journal timestamps come from the wall clock (there is no
// seam), so they are replaced with a fixed value before comparing.
func TestCompatCurrentFixturesMatchWriter(t *testing.T) {
	produced := map[string][]byte{}

	for name, value := range currentStates() {
		home := isolateHome(t)
		if err := state.Write(home, value); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		data, err := os.ReadFile(state.Path(home))
		if err != nil {
			t.Fatal(err)
		}
		produced[filepath.Join("state", name)] = data
	}

	home := isolateHome(t)
	if err := state.WriteManifestAtomic(home, currentManifest()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(state.ManifestPath(home))
	if err != nil {
		t.Fatal(err)
	}
	produced[filepath.Join("manifest", "current_full.json")] = data

	home = isolateHome(t)
	if err := state.WriteManifestAtomic(home, state.Manifest{}); err != nil {
		t.Fatal(err)
	}
	if data, err = os.ReadFile(state.ManifestPath(home)); err != nil {
		t.Fatal(err)
	}
	produced[filepath.Join("manifest", "current_zero.json")] = data

	home = isolateHome(t)
	for _, entry := range [][3]string{
		{state.OpIntent, "run-1", "claude:rules/lsh-odd.md"},
		{state.OpComplete, "run-1", "claude:rules/lsh-odd.md"},
		{state.OpIntent, "run-2", ""},
		{"custom <op>", "run & 3", "é"},
	} {
		if err := state.AppendJournal(home, entry[0], entry[1], entry[2]); err != nil {
			t.Fatal(err)
		}
	}
	if data, err = os.ReadFile(state.JournalPath(home)); err != nil {
		t.Fatal(err)
	}
	produced[filepath.Join("journal", "current.journal")] = journalTimestamp.ReplaceAll(data, []byte(`"ts":"2026-08-12T09:30:00.123456789Z"`))

	for rel, got := range produced {
		path := filepath.Join(compatDir, rel)
		if *updateStateFixtures {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: writer output differs from the frozen fixture\n got: %q\nwant: %q", rel, got, want)
		}
	}
}
