package state_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// processUmask reads the umask without leaving it changed.
func processUmask() fs.FileMode {
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	return fs.FileMode(mask)
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestContractConstants(t *testing.T) {
	for name, pair := range map[string][2]string{
		"HomeEnv":                        {state.HomeEnv, "LSH_HOME"},
		"StateDirName":                   {state.StateDirName, ".lsh"},
		"ManifestSchema":                 {state.ManifestSchema, "lsh.managed-assets/v1"},
		"OrchestratorModeFullDelegation": {state.OrchestratorModeFullDelegation, "full-delegation"},
		"ExtentFull":                     {string(state.ExtentFull), "full"},
		"ExtentMarkerBlock":              {string(state.ExtentMarkerBlock), "marker-block"},
		"OwnershipManaged":               {string(state.OwnershipManaged), "managed"},
		"OwnershipUser":                  {string(state.OwnershipUser), "user"},
		"OpIntent":                       {state.OpIntent, "intent"},
		"OpComplete":                     {state.OpComplete, "complete"},
		"OpTruncated":                    {state.OpTruncated, "truncated"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %q, want %q", name, pair[0], pair[1])
		}
	}
}

func TestContractPathResolution(t *testing.T) {
	tests := []struct {
		name     string
		override string
		homeDir  string
		wantDir  string
	}{
		{name: "default", homeDir: "/h/user", wantDir: "/h/user/.lsh"},
		{name: "default is not cleaned beyond Join", homeDir: "/h/user/../other/", wantDir: "/h/other/.lsh"},
		{name: "empty home gives a relative folder", homeDir: "", wantDir: ".lsh"},
		{name: "relative home stays relative", homeDir: "rel/home", wantDir: "rel/home/.lsh"},
		{name: "absolute override replaces home", override: "/opt/lsh-home", homeDir: "/h/user", wantDir: "/opt/lsh-home"},
		{name: "override is cleaned", override: "/opt//x/../lsh-home/", homeDir: "/h/user", wantDir: "/opt/lsh-home"},
		{name: "override wins over empty home", override: "/opt/lsh-home", homeDir: "", wantDir: "/opt/lsh-home"},
		{name: "relative override is ignored", override: "rel/lsh-home", homeDir: "/h/user", wantDir: "/h/user/.lsh"},
		{name: "dot override is ignored", override: ".", homeDir: "/h/user", wantDir: "/h/user/.lsh"},
		{name: "tilde override is not expanded", override: "~/x", homeDir: "/h/user", wantDir: "/h/user/.lsh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(state.HomeEnv, tt.override)
			if got := state.Dir(tt.homeDir); got != tt.wantDir {
				t.Errorf("Dir = %q, want %q", got, tt.wantDir)
			}
			for label, pair := range map[string][2]string{
				"BackupsDir":   {state.BackupsDir(tt.homeDir), "backups"},
				"Path":         {state.Path(tt.homeDir), "state.json"},
				"ManifestPath": {state.ManifestPath(tt.homeDir), "managed-assets.manifest.json"},
				"JournalPath":  {state.JournalPath(tt.homeDir), "managed-assets.journal"},
			} {
				if want := filepath.Join(tt.wantDir, pair[1]); pair[0] != want {
					t.Errorf("%s = %q, want %q", label, pair[0], want)
				}
			}
		})
	}
}

func TestContractValidateHomeEnv(t *testing.T) {
	for _, tt := range []struct {
		value   string
		wantErr string
	}{
		{value: ""},
		{value: "/abs/path"},
		{value: "/"},
		{value: "rel/path", wantErr: `LSH_HOME must be an absolute path, got "rel/path"`},
		{value: ".", wantErr: `LSH_HOME must be an absolute path, got "."`},
		{value: "~/lsh", wantErr: `LSH_HOME must be an absolute path, got "~/lsh"`},
		{value: " /abs", wantErr: `LSH_HOME must be an absolute path, got " /abs"`},
	} {
		t.Setenv(state.HomeEnv, tt.value)
		err := state.ValidateHomeEnv()
		if tt.wantErr == "" {
			if err != nil {
				t.Errorf("ValidateHomeEnv(%q) = %v, want nil", tt.value, err)
			}
			continue
		}
		if err == nil || err.Error() != tt.wantErr {
			t.Errorf("ValidateHomeEnv(%q) = %v, want %q", tt.value, err, tt.wantErr)
		}
	}
}

// The package takes the home directory as an argument; it never resolves it
// itself. Passing the HOME value must keep every file under that directory.
func TestContractAllFilesStayUnderGivenHome(t *testing.T) {
	home := isolateHome(t)
	if got, err := os.UserHomeDir(); err != nil || got != home {
		t.Fatalf("os.UserHomeDir() = %q, %v; want the isolated home %q", got, err, home)
	}
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteManifestAtomic(home, state.Manifest{Schema: state.ManifestSchema}); err != nil {
		t.Fatal(err)
	}
	if err := state.AppendJournal(home, state.OpIntent, "run", ""); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(home, ".lsh"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := []string{"managed-assets.journal", "managed-assets.manifest.json", "state.json"}
	if !slices.Equal(names, want) {
		t.Fatalf("files under .lsh = %v, want %v (no lock or temp files left behind)", names, want)
	}
	top, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(top) != 1 || top[0].Name() != ".lsh" {
		t.Fatalf("home holds %v, want only .lsh", top)
	}
}

func TestContractReadErrors(t *testing.T) {
	t.Run("missing file is fs.ErrNotExist with the zero state", func(t *testing.T) {
		home := isolateHome(t)
		got, err := state.Read(home)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("Read error = %v, want fs.ErrNotExist", err)
		}
		// Callers use os.IsNotExist, which does not unwrap: the error must be the
		// file system error itself, not a wrapper around it.
		if !os.IsNotExist(err) {
			t.Fatalf("os.IsNotExist(%v) = false", err)
		}
		var pathErr *fs.PathError
		if !errors.As(err, &pathErr) || pathErr.Path != state.Path(home) {
			t.Fatalf("Read error = %#v, want a *fs.PathError naming the state file", err)
		}
		if !reflect.DeepEqual(got, state.InstallState{}) {
			t.Fatalf("Read = %#v, want zero state", got)
		}
		if _, statErr := os.Stat(state.Dir(home)); !errors.Is(statErr, fs.ErrNotExist) {
			t.Fatalf("Read created the state folder: %v", statErr)
		}
	})
	t.Run("directory at the state path", func(t *testing.T) {
		home := isolateHome(t)
		if err := os.MkdirAll(state.Path(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := state.Read(home); err == nil {
			t.Fatal("Read of a directory = nil error")
		}
	})
	t.Run("exact package-owned messages", func(t *testing.T) {
		for content, want := range map[string]string{
			"null":                                "state file must contain a JSON object, not null; restore a valid state file from a backup that keeps your intended persona and installation settings, then retry",
			`{"Persona":"x"}`:                     `state file key "Persona" must be spelled "persona"; rename it and retry`,
			`{"persona":"a","persona":"b","x":1}`: `state file has duplicate "persona" keys; keep exactly one and retry`,
		} {
			home := isolateHome(t)
			mustWriteFile(t, state.Path(home), content)
			got, err := state.Read(home)
			if err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("Read(%s) error = %v, want prefix %q", content, err, want)
			}
			if !reflect.DeepEqual(got, state.InstallState{}) {
				t.Errorf("Read(%s) = %#v, want the zero state next to an error", content, got)
			}
		}
	})
	t.Run("a type error is reported before the persona key checks", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.Path(home), `{"persona":1,"persona":2,"Persona":3}`)
		_, err := state.Read(home)
		var typeErr *json.UnmarshalTypeError
		if !errors.As(err, &typeErr) {
			t.Fatalf("Read error = %v, want a *json.UnmarshalTypeError", err)
		}
	})
	t.Run("a failed read leaves the file untouched", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.Path(home), `{"installed_agents":`)
		if _, err := state.Read(home); err == nil {
			t.Fatal("want error")
		}
		if got := mustReadFile(t, state.Path(home)); got != `{"installed_agents":` {
			t.Fatalf("file changed to %q", got)
		}
	})
}

func TestContractReadDoesNotRewriteTheFile(t *testing.T) {
	home := isolateHome(t)
	legacy := `{"installed_agents":["claude-code"],"components":["theme","engram"],"strict_tdd":true,"orchestrator_mode":"organic","gone":1}`
	mustWriteFile(t, state.Path(home), legacy)
	before, err := os.Stat(state.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	got, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Components, []model.ComponentID{"engram"}) || !got.StrictTDD || got.OrchestratorMode != "organic" {
		t.Fatalf("Read = %#v", got)
	}
	after, err := os.Stat(state.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	if mustReadFile(t, state.Path(home)) != legacy || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("Read migrated or touched the legacy file; upgrade-on-read must stay in memory only")
	}
}

func TestContractReadComponentFilter(t *testing.T) {
	for _, tt := range []struct {
		components string
		want       []model.ComponentID
	}{
		{components: `null`, want: nil},
		{components: `[]`, want: []model.ComponentID{}},
		{components: `["theme","opencode-gentle-logo"]`, want: []model.ComponentID{}},
		{components: `["skills","gga","sdd","context7","persona","permissions","engram"]`, want: []model.ComponentID{"skills", "gga", "sdd", "context7", "persona", "permissions", "engram"}},
		{components: `["engram","theme","engram","ENGRAM"," engram"]`, want: []model.ComponentID{"engram", "engram"}},
	} {
		home := isolateHome(t)
		mustWriteFile(t, state.Path(home), `{"components":`+tt.components+`}`)
		got, err := state.Read(home)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Components, tt.want) {
			t.Errorf("components %s read as %#v, want %#v", tt.components, got.Components, tt.want)
		}
	}

	// The filter belongs to Read, not to the JSON decoder.
	var direct state.InstallState
	if err := json.Unmarshal([]byte(`{"components":["theme","engram"]}`), &direct); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(direct.Components, []model.ComponentID{"theme", "engram"}) {
		t.Errorf("json.Unmarshal components = %v, want unfiltered", direct.Components)
	}
}

func TestContractKnownAndRetiredComponents(t *testing.T) {
	want := []model.ComponentID{"engram", "sdd", "skills", "persona", "permissions", "gga", "context7"}
	if got := state.KnownComponentIDs(); !slices.Equal(got, want) {
		t.Errorf("KnownComponentIDs = %v, want %v", got, want)
	}
	first := state.KnownComponentIDs()
	first[0] = "mutated"
	if state.KnownComponentIDs()[0] != "engram" {
		t.Error("KnownComponentIDs must return a fresh slice on every call")
	}
	for id, retired := range map[model.ComponentID]bool{"gga": true, "context7": true, "sdd": false, "engram": false, "": false, "GGA": false, "theme": false} {
		if got := state.IsRetiredComponent(id); got != retired {
			t.Errorf("IsRetiredComponent(%q) = %t, want %t", id, got, retired)
		}
	}
}

func TestContractUnmarshalJSON(t *testing.T) {
	t.Run("legacy strict_tdd", func(t *testing.T) {
		for doc, want := range map[string]bool{
			`{"strict_tdd":true}`:                          true,
			`{"strict_tdd":false}`:                         false,
			`{"strict_tdd":null}`:                          false,
			`{}`:                                           false,
			`{"Strict_TDD":true}`:                          false,
			`{"StrictTDD":true}`:                           false,
			`{"strict_tdd":true,"strict_tdd":false}`:       false,
			`{"strict_tdd":false,"strict_tdd":true}`:       true,
			`{"strict_` + jsonEscape("0074") + `dd":true}`: true,
		} {
			var s state.InstallState
			if err := json.Unmarshal([]byte(doc), &s); err != nil {
				t.Errorf("%s: %v", doc, err)
				continue
			}
			if s.StrictTDD != want {
				t.Errorf("%s: StrictTDD = %t, want %t", doc, s.StrictTDD, want)
			}
		}
		var s state.InstallState
		if err := json.Unmarshal([]byte(`{"strict_tdd":"yes"}`), &s); err == nil {
			t.Error("a non-boolean strict_tdd must fail to decode")
		}
	})
	t.Run("decoding replaces the receiver", func(t *testing.T) {
		s := state.InstallState{InstalledAgents: []string{"old"}, Persona: "neutral", PersonaPresent: true, StrictTDD: true, RDDMode: "off"}
		if err := json.Unmarshal([]byte(`{"installed_binary_version":"1"}`), &s); err != nil {
			t.Fatal(err)
		}
		if want := (state.InstallState{InstalledBinaryVersion: "1"}); !reflect.DeepEqual(s, want) {
			t.Errorf("after decode = %#v, want %#v (fields absent from the document are reset)", s, want)
		}
	})
	t.Run("a failed decode leaves the receiver unchanged", func(t *testing.T) {
		for _, doc := range []string{`null`, `{"Persona":"x"}`, `{"persona":"a","persona":"b"}`, `[]`, `{"installed_agents":7}`} {
			s := state.InstallState{InstalledAgents: []string{"old"}}
			if err := json.Unmarshal([]byte(doc), &s); err == nil {
				t.Errorf("%s: want error", doc)
			}
			if !reflect.DeepEqual(s, state.InstallState{InstalledAgents: []string{"old"}}) {
				t.Errorf("%s: receiver changed to %#v", doc, s)
			}
		}
	})
	t.Run("marshal never emits in-memory-only fields", func(t *testing.T) {
		data, err := json.Marshal(state.InstallState{StrictTDD: true, PersonaPresent: true})
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != `{"installed_agents":null}` {
			t.Errorf("json.Marshal = %s", data)
		}
	})
}

func TestContractWriteOnDiskEffects(t *testing.T) {
	umask := processUmask()

	t.Run("creates folder and file with fixed modes and exact bytes", func(t *testing.T) {
		home := isolateHome(t)
		if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, PersonaPresent: true, StrictTDD: true}); err != nil {
			t.Fatal(err)
		}
		want := "{\n  \"installed_agents\": [\n    \"claude-code\"\n  ]\n}\n"
		if got := mustReadFile(t, state.Path(home)); got != want {
			t.Errorf("bytes = %q, want %q", got, want)
		}
		dirInfo, err := os.Stat(state.Dir(home))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := dirInfo.Mode().Perm(), fs.FileMode(0o755)&^umask; got != want {
			t.Errorf("state folder mode = %o, want %o", got, want)
		}
		fileInfo, err := os.Lstat(state.Path(home))
		if err != nil {
			t.Fatal(err)
		}
		if !fileInfo.Mode().IsRegular() || fileInfo.Mode().Perm() != 0o644 {
			t.Errorf("state file mode = %v, want regular 0644 regardless of umask", fileInfo.Mode())
		}
	})

	t.Run("nested override folder is created", func(t *testing.T) {
		home := isolateHome(t)
		override := filepath.Join(home, "a", "b", "lsh-home")
		t.Setenv(state.HomeEnv, override)
		if err := state.Write("/ignored/when/override/is/set", state.InstallState{}); err != nil {
			t.Fatal(err)
		}
		if got := mustReadFile(t, filepath.Join(override, "state.json")); got != "{\n  \"installed_agents\": null\n}\n" {
			t.Errorf("bytes = %q", got)
		}
	})

	t.Run("existing file mode is kept and the file is replaced, not edited in place", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.Path(home), "{}")
		if err := os.Chmod(state.Path(home), 0o600); err != nil {
			t.Fatal(err)
		}
		hardLink := filepath.Join(home, "old-link")
		if err := os.Link(state.Path(home), hardLink); err != nil {
			t.Fatal(err)
		}
		if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}}); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(state.Path(home))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o, want the existing 0600 kept", info.Mode().Perm())
		}
		if got := mustReadFile(t, hardLink); got != "{}" {
			t.Errorf("old hard link now reads %q; the write must replace the directory entry, not truncate the file", got)
		}
	})

	t.Run("identical content is a no-op", func(t *testing.T) {
		home := isolateHome(t)
		value := state.InstallState{InstalledAgents: []string{"claude-code"}, RDDMode: "off"}
		if err := state.Write(home, value); err != nil {
			t.Fatal(err)
		}
		past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
		if err := os.Chtimes(state.Path(home), past, past); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(state.Path(home))
		if err != nil {
			t.Fatal(err)
		}
		if err := state.Write(home, value); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(state.Path(home))
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(before, after) || !after.ModTime().Equal(past) {
			t.Error("writing unchanged state replaced or touched the file")
		}
	})

	t.Run("symlinked state file is refused and left alone", func(t *testing.T) {
		home := isolateHome(t)
		target := filepath.Join(home, "elsewhere.json")
		mustWriteFile(t, target, "{}")
		if err := os.MkdirAll(state.Dir(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, state.Path(home)); err != nil {
			t.Fatal(err)
		}
		err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}})
		want := fmt.Sprintf("read existing file %q: refusing to read symlink %q", state.Path(home), state.Path(home))
		if err == nil || err.Error() != want {
			t.Fatalf("Write error = %v, want %q", err, want)
		}
		if got := mustReadFile(t, target); got != "{}" {
			t.Errorf("symlink target changed to %q", got)
		}
		// WriteReconciled only forgives the error when the wanted bytes are visible.
		if err := state.WriteReconciled(home, state.InstallState{InstalledAgents: []string{"claude-code"}}); err == nil || err.Error() != want {
			t.Errorf("WriteReconciled error = %v, want the write error %q", err, want)
		}
	})

	t.Run("state folder that is a regular file", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.Dir(home), "not a directory")
		if err := state.Write(home, state.InstallState{}); err == nil {
			t.Fatal("Write under a regular file = nil error")
		}
		if err := state.WriteReconciled(home, state.InstallState{}); err == nil {
			t.Fatal("WriteReconciled under a regular file = nil error")
		}
		if got := mustReadFile(t, state.Dir(home)); got != "not a directory" {
			t.Errorf("blocking file changed to %q", got)
		}
	})

	t.Run("WriteReconciled writes like Write on success", func(t *testing.T) {
		home := isolateHome(t)
		if err := state.WriteReconciled(home, state.InstallState{InstalledAgents: []string{}}); err != nil {
			t.Fatal(err)
		}
		if got := mustReadFile(t, state.Path(home)); got != "{\n  \"installed_agents\": []\n}\n" {
			t.Errorf("bytes = %q", got)
		}
	})
}

// Values that do not survive a write/read cycle. They are pinned because the
// callers were written against them.
func TestContractLossyRoundTrips(t *testing.T) {
	home := isolateHome(t)
	in := state.InstallState{
		InstalledAgents:        nil,
		Components:             []model.ComponentID{},
		Skills:                 []model.SkillID{},
		CommunityTools:         []string{},
		ClaudeModelAssignments: map[string]string{},
		ClaudePhaseAssignments: map[string]state.ClaudePhaseAssignmentState{},
		Persona:                "",
		PersonaPresent:         true,
		StrictTDD:              true,
		LastUpdateCheck:        &time.Time{},
	}
	if err := state.Write(home, in); err != nil {
		t.Fatal(err)
	}
	if got, want := mustReadFile(t, state.Path(home)), "{\n  \"installed_agents\": null,\n  \"last_update_check\": \"0001-01-01T00:00:00Z\"\n}\n"; got != want {
		t.Fatalf("bytes = %q, want %q", got, want)
	}
	out, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	if out.InstalledAgents != nil || out.Components != nil || out.Skills != nil || out.CommunityTools != nil ||
		out.ClaudeModelAssignments != nil || out.ClaudePhaseAssignments != nil || out.PersonaPresent || out.StrictTDD {
		t.Fatalf("round trip = %#v, want empty collections, empty-persona presence and StrictTDD dropped", out)
	}
	if out.LastUpdateCheck == nil || !out.LastUpdateCheck.IsZero() {
		t.Fatalf("a non-nil zero time must be written and read back, got %v", out.LastUpdateCheck)
	}
}

func TestContractMergeAgents(t *testing.T) {
	for _, tt := range []struct {
		existing, added, want []string
	}{
		{nil, nil, []string{}},
		{[]string{}, []string{}, []string{}},
		{nil, []string{"b", "a", "b"}, []string{"b", "a"}},
		{[]string{"a", "b", "a"}, []string{"c", "b"}, []string{"a", "b", "c"}},
		{[]string{"a"}, []string{"A", "", " a"}, []string{"a", "A", "", " a"}},
	} {
		got := state.MergeAgents(state.InstallState{InstalledAgents: tt.existing}, tt.added)
		if got.InstalledAgents == nil || !slices.Equal(got.InstalledAgents, tt.want) {
			t.Errorf("MergeAgents(%v, %v) agents = %#v, want non-nil %v", tt.existing, tt.added, got.InstalledAgents, tt.want)
		}
	}

	when := time.Date(2026, 8, 12, 9, 30, 0, 0, time.UTC)
	existing := state.InstallState{
		InstalledAgents:        []string{"a"},
		Components:             []model.ComponentID{"engram"},
		ClaudeModelAssignments: map[string]string{"k": "v"},
		Persona:                "neutral",
		PersonaPresent:         true,
		StrictTDD:              true,
		OrchestratorMode:       "organic",
		LastSyncedAt:           &when,
	}
	added := []string{"b"}
	merged := state.MergeAgents(existing, added)
	if merged.StrictTDD {
		t.Error("MergeAgents must drop StrictTDD")
	}
	if merged.OrchestratorMode != "" {
		t.Errorf("MergeAgents OrchestratorMode = %q; the current contract does not carry it over", merged.OrchestratorMode)
	}
	if !merged.PersonaPresent || merged.Persona != "neutral" || merged.LastSyncedAt != &when {
		t.Errorf("MergeAgents lost persona presence or the timestamp pointer: %#v", merged)
	}
	if !slices.Equal(existing.InstalledAgents, []string{"a"}) || !slices.Equal(added, []string{"b"}) {
		t.Error("MergeAgents changed its inputs")
	}
	merged.InstalledAgents[0] = "changed"
	if existing.InstalledAgents[0] != "a" {
		t.Error("MergeAgents result shares the agent slice with its input")
	}
}

func TestContractSelectionHelpers(t *testing.T) {
	t.Run("SetSelection", func(t *testing.T) {
		when := time.Date(2026, 8, 12, 9, 30, 0, 0, time.UTC)
		s := state.InstallState{
			InstalledAgents: []string{"claude-code"}, SDDMode: "multi", StrictTDD: true, Persona: "neutral", PersonaPresent: true,
			CommunityTools: []string{"codegraph"}, ClaudeModelAssignments: map[string]string{"k": "v"}, LastSyncedAt: &when,
		}
		selection := model.Selection{
			Agents:         []model.AgentID{"other-agent"},
			Components:     []model.ComponentID{"engram", "sdd", "gga", "unknown-component", "context7", "engram"},
			Skills:         []model.SkillID{"work-unit-commits"},
			Persona:        "ignored",
			Preset:         "custom",
			SDDMode:        "single",
			StrictTDD:      true,
			CommunityTools: []model.CommunityToolID{"ignored"},
		}
		s.SetSelection(selection)
		want := state.InstallState{
			InstalledAgents: []string{"claude-code"}, Persona: "neutral", PersonaPresent: true,
			CommunityTools: []string{"codegraph"}, ClaudeModelAssignments: map[string]string{"k": "v"}, LastSyncedAt: &when,
			SelectionConfigured: true,
			Components:          []model.ComponentID{"engram", "unknown-component", "engram"},
			Skills:              []model.SkillID{"work-unit-commits"},
			Preset:              "custom",
		}
		if !reflect.DeepEqual(s, want) {
			t.Fatalf("after SetSelection = %#v, want %#v", s, want)
		}
		selection.Skills[0] = "changed"
		if s.Skills[0] != "work-unit-commits" {
			t.Error("SetSelection must copy the skills slice")
		}

		var empty state.InstallState
		empty.SetSelection(model.Selection{Components: []model.ComponentID{"sdd", "gga"}, Skills: []model.SkillID{}})
		if !empty.SelectionConfigured || empty.Components != nil || empty.Skills != nil {
			t.Errorf("SetSelection with nothing active = %#v, want configured with nil components and skills", empty)
		}
	})

	t.Run("RestoreSelection", func(t *testing.T) {
		untouched := model.Selection{Components: []model.ComponentID{"keep"}, Skills: []model.SkillID{"keep"}, Preset: "keep", SDDMode: "keep", StrictTDD: true}
		selection := untouched
		state.InstallState{Components: []model.ComponentID{"engram"}, Skills: []model.SkillID{"x"}, Preset: "custom"}.RestoreSelection(&selection)
		if !reflect.DeepEqual(selection, untouched) {
			t.Errorf("RestoreSelection without SelectionConfigured changed the selection: %#v", selection)
		}

		s := state.InstallState{
			SelectionConfigured: true,
			Components:          []model.ComponentID{"sdd", "skills", "context7", "theme", "gga"},
			Skills:              []model.SkillID{"work-unit-commits"},
			Preset:              "custom",
			SDDMode:             "multi",
			StrictTDD:           true,
			Persona:             "neutral",
			CommunityTools:      []string{"codegraph"},
		}
		selection = model.Selection{
			Agents: []model.AgentID{"claude-code"}, Persona: "kept", SDDMode: "single", StrictTDD: true,
			CommunityTools: []model.CommunityToolID{"kept"},
		}
		s.RestoreSelection(&selection)
		want := model.Selection{
			Agents: []model.AgentID{"claude-code"}, Persona: "kept", CommunityTools: []model.CommunityToolID{"kept"},
			Components: []model.ComponentID{"skills", "theme"},
			Skills:     []model.SkillID{"work-unit-commits"},
			Preset:     "custom",
		}
		if !reflect.DeepEqual(selection, want) {
			t.Fatalf("RestoreSelection = %#v, want %#v", selection, want)
		}
		selection.Skills[0] = "changed"
		if s.Skills[0] != "work-unit-commits" {
			t.Error("RestoreSelection must copy the skills slice")
		}

		selection = model.Selection{Components: []model.ComponentID{"old"}, Skills: []model.SkillID{"old"}, Preset: "old"}
		state.InstallState{SelectionConfigured: true, Components: []model.ComponentID{"sdd"}, Skills: []model.SkillID{}}.RestoreSelection(&selection)
		if selection.Components != nil || selection.Skills != nil || selection.Preset != "" {
			t.Errorf("RestoreSelection of an empty configured selection = %#v, want nil components, nil skills, empty preset", selection)
		}
	})

	t.Run("ListsComponent and DropRetiredComponents", func(t *testing.T) {
		s := state.InstallState{Components: []model.ComponentID{"gga", "engram", "context7", "sdd", "gga"}}
		for id, want := range map[model.ComponentID]bool{"gga": true, "context7": true, "sdd": true, "skills": false, "": false, "GGA": false} {
			if got := s.ListsComponent(id); got != want {
				t.Errorf("ListsComponent(%q) = %t, want %t", id, got, want)
			}
		}
		original := s.Components
		s.DropRetiredComponents()
		if !slices.Equal(s.Components, []model.ComponentID{"engram", "sdd"}) {
			t.Errorf("after DropRetiredComponents = %v, want [engram sdd]", s.Components)
		}
		if !slices.Equal(original, []model.ComponentID{"gga", "engram", "context7", "sdd", "gga"}) {
			t.Errorf("DropRetiredComponents changed the slice it was given: %v", original)
		}

		var none state.InstallState
		none.DropRetiredComponents()
		if none.Components != nil {
			t.Errorf("DropRetiredComponents on nil = %#v, want nil", none.Components)
		}
		onlyRetired := state.InstallState{Components: []model.ComponentID{"gga", "context7"}}
		onlyRetired.DropRetiredComponents()
		if onlyRetired.Components == nil || len(onlyRetired.Components) != 0 {
			t.Errorf("DropRetiredComponents leaving nothing = %#v, want an empty non-nil slice", onlyRetired.Components)
		}
	})
}

func TestContractManifestFile(t *testing.T) {
	umask := processUmask()

	t.Run("missing manifest", func(t *testing.T) {
		home := isolateHome(t)
		got, err := state.ReadManifest(home)
		if !os.IsNotExist(err) {
			t.Fatalf("os.IsNotExist(%v) = false", err)
		}
		if !errors.Is(err, fs.ErrNotExist) || !reflect.DeepEqual(got, state.Manifest{}) {
			t.Fatalf("ReadManifest = %#v, %v; want zero manifest and fs.ErrNotExist", got, err)
		}
	})

	t.Run("exact bytes, modes and round trip", func(t *testing.T) {
		home := isolateHome(t)
		m := state.Manifest{
			Schema:   state.ManifestSchema,
			Producer: state.Producer{BinaryVersion: "1.0.0", Commit: "abc"},
			Resources: []state.ManifestResource{{
				ID: "r<1>", Adapter: "claude-code", Target: "/t",
				OwnedExtent: state.OwnedExtent{Kind: state.ExtentMarkerBlock, MarkerID: "m", Start: 1, End: 2, Ownership: state.OwnershipManaged},
				Desired:     "d",
			}},
		}
		if err := state.WriteManifestAtomic(home, m); err != nil {
			t.Fatal(err)
		}
		want := `{
  "schema": "lsh.managed-assets/v1",
  "producer": {
    "binary_version": "1.0.0",
    "commit": "abc"
  },
  "bundle": {
    "algo": "",
    "digest": ""
  },
  "resources": [
    {
      "id": "r` + jsonEscape("003c") + `1` + jsonEscape("003e") + `",
      "adapter": "claude-code",
      "target": "/t",
      "owned_extent": {
        "kind": "marker-block",
        "marker_id": "m",
        "start": 1,
        "end": 2,
        "ownership": "managed"
      },
      "desired": "d"
    }
  ]
}
`
		if got := mustReadFile(t, state.ManifestPath(home)); got != want {
			t.Errorf("manifest bytes = %s\nwant %s", got, want)
		}
		info, err := os.Stat(state.ManifestPath(home))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Errorf("manifest mode = %o, want 0644", info.Mode().Perm())
		}
		dirInfo, err := os.Stat(state.Dir(home))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := dirInfo.Mode().Perm(), fs.FileMode(0o755)&^umask; got != want {
			t.Errorf("state folder mode = %o, want %o", got, want)
		}
		back, err := state.ReadManifest(home)
		if err != nil || !reflect.DeepEqual(back, m) {
			t.Errorf("ReadManifest = %#v, %v; want %#v", back, err, m)
		}
	})

	t.Run("the bundle is written as given, never recomputed or checked", func(t *testing.T) {
		home := isolateHome(t)
		m := state.Manifest{Schema: "anything/v7", Bundle: state.BundleDigest{Algo: "md5", Digest: "stale"}}
		if err := state.WriteManifestAtomic(home, m); err != nil {
			t.Fatal(err)
		}
		back, err := state.ReadManifest(home)
		if err != nil || !reflect.DeepEqual(back, m) {
			t.Errorf("ReadManifest = %#v, %v; want %#v", back, err, m)
		}
	})

	t.Run("symlinked manifest is refused", func(t *testing.T) {
		home := isolateHome(t)
		target := filepath.Join(home, "elsewhere.json")
		mustWriteFile(t, target, "{}")
		if err := os.MkdirAll(state.Dir(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, state.ManifestPath(home)); err != nil {
			t.Fatal(err)
		}
		err := state.WriteManifestAtomic(home, state.Manifest{Schema: state.ManifestSchema})
		if err == nil || !strings.Contains(err.Error(), "refusing to read symlink") {
			t.Fatalf("WriteManifestAtomic error = %v", err)
		}
		if got := mustReadFile(t, target); got != "{}" {
			t.Errorf("symlink target changed to %q", got)
		}
	})
}

func TestContractBundleDigest(t *testing.T) {
	sum := func(canonical string) string {
		digest := sha256.Sum256([]byte(canonical))
		return hex.EncodeToString(digest[:])
	}
	base := state.Manifest{
		Schema:   state.ManifestSchema,
		Producer: state.Producer{BinaryVersion: "1.0.0", Commit: "abc"},
		Bundle:   state.BundleDigest{Algo: "x", Digest: "y"},
		Resources: []state.ManifestResource{
			{ID: "b", Adapter: "ad", Target: "/b", OwnedExtent: state.OwnedExtent{Kind: state.ExtentFull, Ownership: state.OwnershipUser}, Desired: "<d&2>", Observed: "o"},
			{ID: "a", Adapter: "ad", Target: "/a", OwnedExtent: state.OwnedExtent{Kind: state.ExtentMarkerBlock, MarkerID: "m", Start: 3, End: 9, Ownership: state.OwnershipManaged}, Desired: "d1"},
		},
	}
	// The digest input: compact JSON, producer then resources sorted by ID,
	// each resource reduced to id, owned_extent and desired, with the JSON
	// encoder's default escaping of <, > and &.
	canonical := `{"producer":{"binary_version":"1.0.0","commit":"abc"},"resources":[` +
		`{"id":"a","owned_extent":{"kind":"marker-block","marker_id":"m","start":3,"end":9,"ownership":"managed"},"desired":"d1"},` +
		`{"id":"b","owned_extent":{"kind":"full","ownership":"user"},"desired":"` + jsonEscape("003c") + `d` + jsonEscape("0026") + `2` + jsonEscape("003e") + `"}]}`
	want := sum(canonical)
	if got := state.ComputeBundleDigest(base); got != want {
		t.Fatalf("ComputeBundleDigest = %s, want sha256 of the canonical form %s", got, want)
	}

	if got := state.ComputeBundleDigest(state.Manifest{}); got != sum(`{"producer":{"binary_version":"","commit":""},"resources":[]}`) {
		t.Errorf("digest of the zero manifest = %s, want the hash of an empty resource array (not null)", got)
	}

	variants := map[string]func(m *state.Manifest){
		"schema":         func(m *state.Manifest) { m.Schema = "other" },
		"bundle":         func(m *state.Manifest) { m.Bundle = state.BundleDigest{} },
		"observed":       func(m *state.Manifest) { m.Resources[0].Observed = "changed" },
		"adapter":        func(m *state.Manifest) { m.Resources[0].Adapter = "changed" },
		"target":         func(m *state.Manifest) { m.Resources[1].Target = "changed" },
		"resource order": func(m *state.Manifest) { m.Resources[0], m.Resources[1] = m.Resources[1], m.Resources[0] },
	}
	for name, mutate := range variants {
		m := base
		m.Resources = slices.Clone(base.Resources)
		mutate(&m)
		if got := state.ComputeBundleDigest(m); got != want {
			t.Errorf("changing %s changed the digest", name)
		}
	}
	changing := map[string]func(m *state.Manifest){
		"producer version": func(m *state.Manifest) { m.Producer.BinaryVersion = "1.0.1" },
		"producer commit":  func(m *state.Manifest) { m.Producer.Commit = "abd" },
		"desired":          func(m *state.Manifest) { m.Resources[0].Desired = "changed" },
		"id":               func(m *state.Manifest) { m.Resources[0].ID = "c" },
		"extent kind":      func(m *state.Manifest) { m.Resources[0].OwnedExtent.Kind = state.ExtentMarkerBlock },
		"extent ownership": func(m *state.Manifest) { m.Resources[0].OwnedExtent.Ownership = state.OwnershipManaged },
		"extent range":     func(m *state.Manifest) { m.Resources[1].OwnedExtent.End = 10 },
		"extra resource":   func(m *state.Manifest) { m.Resources = append(m.Resources, state.ManifestResource{ID: "z"}) },
	}
	for name, mutate := range changing {
		m := base
		m.Resources = slices.Clone(base.Resources)
		mutate(&m)
		if got := state.ComputeBundleDigest(m); got == want {
			t.Errorf("changing %s did not change the digest", name)
		}
	}

	order := []string{base.Resources[0].ID, base.Resources[1].ID}
	with := base.WithBundleDigest()
	if with.Bundle != (state.BundleDigest{Algo: "sha256", Digest: want}) {
		t.Errorf("WithBundleDigest bundle = %#v", with.Bundle)
	}
	if base.Bundle != (state.BundleDigest{Algo: "x", Digest: "y"}) {
		t.Error("WithBundleDigest changed its receiver")
	}
	if base.Resources[0].ID != order[0] || base.Resources[1].ID != order[1] || with.Resources[0].ID != order[0] {
		t.Error("computing the digest reordered the caller's resources")
	}
}

var journalLine = regexp.MustCompile(`^\{"ts":"(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z)","op":"[^"]*","run_id":"[^"]*"(,"resource":"[^"]*")?\}$`)

func TestContractJournalAppend(t *testing.T) {
	umask := processUmask()
	home := isolateHome(t)

	if entries, err := state.ReadJournal(home); entries != nil || err != nil {
		t.Fatalf("ReadJournal without a file = %#v, %v; want nil, nil", entries, err)
	}
	if _, err := os.Stat(state.Dir(home)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("ReadJournal created the state folder")
	}

	before := time.Now().UTC().Add(-time.Second)
	if err := state.AppendJournal(home, state.OpIntent, "run-1", "res-1"); err != nil {
		t.Fatal(err)
	}
	if err := state.AppendJournal(home, "", "", ""); err != nil {
		t.Fatalf("AppendJournal does not validate its arguments, got %v", err)
	}
	after := time.Now().UTC().Add(time.Second)

	raw := mustReadFile(t, state.JournalPath(home))
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	if len(lines) != 2 || !strings.HasSuffix(raw, "\n") {
		t.Fatalf("journal = %q, want two newline-terminated lines", raw)
	}
	for _, line := range lines {
		match := journalLine.FindStringSubmatch(line)
		if match == nil {
			t.Fatalf("journal line %q does not have the compact ts/op/run_id[/resource] shape", line)
		}
		ts, err := time.Parse(time.RFC3339Nano, match[1])
		if err != nil || ts.Before(before) || ts.After(after) {
			t.Errorf("journal timestamp %q is not the current UTC time (%v)", match[1], err)
		}
	}
	if !strings.Contains(lines[0], `"op":"intent","run_id":"run-1","resource":"res-1"}`) {
		t.Errorf("first line = %q", lines[0])
	}
	if !strings.HasSuffix(lines[1], `"op":"","run_id":""}`) {
		t.Errorf("second line = %q, want run_id kept and an empty resource omitted", lines[1])
	}

	info, err := os.Stat(state.JournalPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := info.Mode().Perm(), fs.FileMode(0o644)&^umask; got != want {
		t.Errorf("journal mode = %o, want %o", got, want)
	}

	entries, err := state.ReadJournal(home)
	if err != nil || len(entries) != 2 {
		t.Fatalf("ReadJournal = %#v, %v", entries, err)
	}
	if entries[0].Op != "intent" || entries[0].RunID != "run-1" || entries[0].Resource != "res-1" || entries[1] != (state.JournalEntry{TS: entries[1].TS}) {
		t.Errorf("entries = %#v", entries)
	}

	// Appending keeps what is already there, whatever it is, and keeps an
	// existing file's mode.
	if err := os.WriteFile(state.JournalPath(home), []byte("foreign line without newline"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state.JournalPath(home), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := state.AppendJournal(home, state.OpComplete, "run-2", ""); err != nil {
		t.Fatal(err)
	}
	raw = mustReadFile(t, state.JournalPath(home))
	if !strings.HasPrefix(raw, `foreign line without newline{"ts":"`) {
		t.Errorf("journal = %q, want the new record appended directly after existing bytes", raw)
	}
	if info, err = os.Stat(state.JournalPath(home)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("journal mode after append = %v, %v; want 0600 kept", info.Mode().Perm(), err)
	}
}

func TestContractJournalCap(t *testing.T) {
	const capBytes = 1 << 20
	record := func(t *testing.T, home string) int {
		t.Helper()
		probe := isolateHome(t)
		if err := state.AppendJournal(probe, state.OpIntent, "run", "resource"); err != nil {
			t.Fatal(err)
		}
		size := len(mustReadFile(t, state.JournalPath(probe)))
		t.Setenv("HOME", home)
		return size
	}

	t.Run("a file that ends above the cap is replaced by one marker", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.JournalPath(home), strings.Repeat("x", capBytes))
		if err := os.Chmod(state.JournalPath(home), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := state.AppendJournal(home, state.OpIntent, "lost-run", "lost-resource"); err != nil {
			t.Fatal(err)
		}
		raw := mustReadFile(t, state.JournalPath(home))
		marker := regexp.MustCompile(`^\{"ts":"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z","op":"truncated"\}\n$`)
		if !marker.MatchString(raw) {
			t.Fatalf("journal after cap = %q, want exactly one truncated marker without run_id", raw)
		}
		entries, err := state.ReadJournal(home)
		if err != nil || len(entries) != 1 || entries[0].Op != state.OpTruncated || entries[0].RunID != "" || entries[0].Resource != "" {
			t.Fatalf("ReadJournal after cap = %#v, %v; the record that triggered the cap is dropped too", entries, err)
		}
		info, err := os.Stat(state.JournalPath(home))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("journal mode after cap = %v, %v; want the existing mode kept", info.Mode().Perm(), err)
		}
	})

	t.Run("a file that ends exactly at the cap is kept", func(t *testing.T) {
		home := isolateHome(t)
		recordSize := record(t, home)
		padding := strings.Repeat("\n", capBytes-recordSize)
		mustWriteFile(t, state.JournalPath(home), padding)
		// Timestamps vary in length (trailing zeros are trimmed), so retry
		// until one append lands exactly on the cap.
		for attempt := 0; attempt < 200; attempt++ {
			mustWriteFile(t, state.JournalPath(home), padding)
			if err := state.AppendJournal(home, state.OpIntent, "run", "resource"); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(state.JournalPath(home))
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() == capBytes {
				entries, err := state.ReadJournal(home)
				if err != nil || len(entries) != 1 || entries[0].Op != state.OpIntent {
					t.Fatalf("ReadJournal at the cap = %#v, %v", entries, err)
				}
				return
			}
			if info.Size() > capBytes {
				t.Fatalf("journal grew to %d bytes without being capped", info.Size())
			}
		}
		t.Skip("no append landed exactly on the cap")
	})
}

func TestContractJournalRead(t *testing.T) {
	t.Run("a line longer than 1 MiB is an error, not a skipped line", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.JournalPath(home), `{"ts":"t","op":"intent","run_id":"ok"}`+"\n"+strings.Repeat("x", 1<<20+1)+"\n")
		entries, err := state.ReadJournal(home)
		if !errors.Is(err, bufio.ErrTooLong) || entries != nil {
			t.Fatalf("ReadJournal = %#v, %v; want nil and bufio.ErrTooLong", entries, err)
		}
	})
	t.Run("a line just under the limit is read", func(t *testing.T) {
		home := isolateHome(t)
		long := strings.Repeat("r", 1<<20-100)
		mustWriteFile(t, state.JournalPath(home), `{"ts":"t","op":"intent","run_id":"ok","resource":"`+long+`"}`+"\n")
		entries, err := state.ReadJournal(home)
		if err != nil || len(entries) != 1 || entries[0].Resource != long {
			t.Fatalf("ReadJournal = %d entries, %v", len(entries), err)
		}
	})
	t.Run("a directory at the journal path", func(t *testing.T) {
		home := isolateHome(t)
		if err := os.MkdirAll(state.JournalPath(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if entries, err := state.ReadJournal(home); err == nil || entries != nil {
			t.Fatalf("ReadJournal of a directory = %#v, %v; want an error", entries, err)
		}
		if err := state.AppendJournal(home, state.OpIntent, "run", ""); err == nil {
			t.Fatal("AppendJournal onto a directory = nil error")
		}
	})
	t.Run("only noise yields nil", func(t *testing.T) {
		home := isolateHome(t)
		mustWriteFile(t, state.JournalPath(home), "\n\nnot json\n[]\n")
		if entries, err := state.ReadJournal(home); entries != nil || err != nil {
			t.Fatalf("ReadJournal = %#v, %v; want nil, nil", entries, err)
		}
	})
	t.Run("entries marshal with fixed key order", func(t *testing.T) {
		data, err := json.Marshal(state.JournalEntry{TS: "t", Op: "o", RunID: "r", Resource: "x"})
		if err != nil || !bytes.Equal(data, []byte(`{"ts":"t","op":"o","run_id":"r","resource":"x"}`)) {
			t.Fatalf("json.Marshal = %s, %v", data, err)
		}
	})
}

// jsonEscape returns the six-character JSON escape for a code point given as
// four hex digits, built at run time so the source holds no escape sequence.
func jsonEscape(hex4 string) string {
	return string([]byte{'\\', 'u'}) + hex4
}
