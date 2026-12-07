package agentguidance

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
)

// These tests drive the orchestrator module plan (prepare, stage, finalize,
// restore) through the entry points in orchestrator_module_legacy_test.go,
// always under a temporary Claude config directory.

// moduleInstallFixture returns a fresh base directory, the Claude config
// directory and module directory under it (neither created yet), and the five
// legacy Claude modules.
func moduleInstallFixture(t *testing.T) (base, configDir, dir string, modules []orchestratorModule) {
	t.Helper()
	modules = buildClaudeTestModules(t).modules
	if len(modules) != 5 || modules[3].name != "writer" || modules[4].name != "skills" {
		t.Fatalf("Claude bundle modules = %d, want delegation, verification, maintenance, writer, skills", len(modules))
	}
	base = t.TempDir()
	configDir = filepath.Join(base, "claude")
	dir = filepath.Join(configDir, "lsh", "orchestrator")
	return base, configDir, dir, modules
}

// writeModuleTestFile writes content to path with exactly mode, creating the
// parent directories; the explicit chmod defeats the umask.
func writeModuleTestFile(t *testing.T, path, content string, mode fs.FileMode) {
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

// moduleLedgerJSON is the exact ledger body finalize writes for files.
func moduleLedgerJSON(files map[string]string) string {
	body, err := json.MarshalIndent(orchestratorModuleLedger{Version: 1, Files: files}, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(body) + "\n"
}

// moduleHashes maps each module file to the ownership hash of its content.
func moduleHashes(modules []orchestratorModule) map[string]string {
	hashes := make(map[string]string, len(modules))
	for _, module := range modules {
		hashes[module.file] = managedownership.Hash([]byte(module.content))
	}
	return hashes
}

// assertModuleFile checks the bytes at path and its full mode, type bits
// included.
func assertModuleFile(t *testing.T, path, want string, mode fs.FileMode) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if string(data) != want || info.Mode() != mode {
		t.Fatalf("%s = %q mode %v, want %q mode %v", path, data, info.Mode(), want, mode)
	}
}

// snapshotModuleTree records every path under root (root included) with its
// mode and, for a regular file its bytes, for a symlink its target. Symlinks
// are not followed.
func snapshotModuleTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		mode := info.Mode()
		switch {
		case mode&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			tree[path] = mode.String() + " -> " + target
		case mode.IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			tree[path] = mode.String() + " " + string(data)
		default:
			tree[path] = mode.String()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return tree
}

// runModuleInstall prepares, stages and finalizes modules under configDir.
func runModuleInstall(t *testing.T, configDir string, modules []orchestratorModule) *orchestratorModuleInstall {
	t.Helper()
	install, err := prepareOrchestratorModuleInstall(configDir, modules)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := install.stage(); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := install.finalize(); err != nil {
		t.Fatalf("finalize: %v", err)
	}
	return install
}

// k26LedgerPath is the ownership ledger inside the module directory.
func k26LedgerPath(dir string) string {
	return filepath.Join(dir, orchestratorModuleLedgerName)
}

// k26ModulePath is the file of the named module inside the module directory.
func k26ModulePath(dir, name string) string {
	return filepath.Join(dir, orchestratorModuleFile(name))
}

// k26Hash is the ownership hash of content.
func k26Hash(content string) string {
	return managedownership.Hash([]byte(content))
}

func TestAssertModuleFileNativePermissions(t *testing.T) {
	cases := []struct {
		name string
		mode fs.FileMode
	}{
		{"private writable", 0o600},
		{"shared writable", 0o644},
		{"executable", 0o755},
		{"read only", 0o444},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "module.md")
			writeModuleTestFile(t, path, "module content\n", tc.mode)
			assertModuleFile(t, path, "module content\n", tc.mode)
		})
	}
}

func TestOrchestratorModuleInstallStagesThenFinalizesLedger(t *testing.T) {
	for _, symlinked := range []bool{false, true} {
		name := "real config dir"
		if symlinked {
			name = "symlinked config dir"
		}
		t.Run(name, func(t *testing.T) {
			base, configDir, dir, modules := moduleInstallFixture(t)
			if symlinked {
				// A symlinked config root is accepted; symlinked lsh or
				// module directories are not.
				realDir := filepath.Join(base, "real-claude")
				if err := os.Mkdir(realDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(realDir, configDir); err != nil {
					t.Fatal(err)
				}
			}
			lshDir := filepath.Join(configDir, "lsh")
			ledger := k26LedgerPath(dir)

			install, err := prepareOrchestratorModuleInstall(configDir, modules)
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			if err := install.finalize(); err == nil {
				t.Fatalf("finalize before stage succeeded")
			}
			if _, err := os.Lstat(lshDir); !os.IsNotExist(err) {
				t.Fatalf("prepare or early finalize created directories: %v", err)
			}

			if err := install.stage(); err != nil {
				t.Fatalf("stage: %v", err)
			}
			if _, err := os.Lstat(ledger); !os.IsNotExist(err) {
				t.Fatalf("ledger exists before finalize: %v", err)
			}
			for _, module := range modules {
				assertModuleFile(t, filepath.Join(dir, module.file), module.content, 0o644)
			}
			for _, created := range []string{lshDir, dir} {
				info, err := os.Lstat(created)
				if err != nil || !info.IsDir() {
					var mode fs.FileMode
					if info != nil {
						mode = info.Mode()
					}
					t.Fatalf("created directory %s = %v (%v), want real directory", created, mode, err)
				}
				if info.Mode().Perm()&^0o700 != 0 {
					t.Fatalf("created directory %s mode = %v, want private directory", created, info.Mode())
				}
			}

			if err := install.finalize(); err != nil {
				t.Fatalf("finalize: %v", err)
			}
			assertModuleFile(t, ledger, moduleLedgerJSON(moduleHashes(modules)), 0o644)

			before := snapshotModuleTree(t, base)
			again := runModuleInstall(t, configDir, modules)
			if len(again.writes) != 0 || len(again.retire) != 0 || again.writeLedger {
				t.Fatalf("repeated plan writes=%d retire=%d ledger=%v, want no mutation", len(again.writes), len(again.retire), again.writeLedger)
			}
			if after := snapshotModuleTree(t, base); !reflect.DeepEqual(before, after) {
				t.Fatalf("repeated install changed the tree:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

func TestOrchestratorModuleInstallUpdatesOwnedAndAdoptsIdentical(t *testing.T) {
	_, configDir, dir, modules := moduleInstallFixture(t)
	last := len(modules) - 1
	owned := filepath.Join(dir, modules[last-1].file)
	identical := filepath.Join(dir, modules[last].file)
	ledger := k26LedgerPath(dir)

	writeModuleTestFile(t, owned, "previous release\n", 0o600)
	writeModuleTestFile(t, identical, modules[last].content, 0o640)
	writeModuleTestFile(t, ledger, moduleLedgerJSON(map[string]string{
		modules[last-1].file: k26Hash("previous release\n"),
	}), 0o600)

	install := runModuleInstall(t, configDir, modules)
	if want := len(modules) - 1; len(install.writes) != want {
		t.Fatalf("writes = %d, want %d (owned update and new modules)", len(install.writes), want)
	}
	assertModuleFile(t, owned, modules[last-1].content, 0o600)
	assertModuleFile(t, identical, modules[last].content, 0o640)
	assertModuleFile(t, ledger, moduleLedgerJSON(moduleHashes(modules)), 0o600)
}

// k26PreflightCase is the mutable fixture a rejected-preflight row arranges.
type k26PreflightCase struct {
	base, configDir, dir string
	modules              []orchestratorModule
}

func TestOrchestratorModuleInstallRejectsBeforeAnyWrite(t *testing.T) {
	ledgerBody := func(t *testing.T, c *k26PreflightCase, body string) {
		writeModuleTestFile(t, k26LedgerPath(c.dir), body, 0o644)
	}
	link := func(t *testing.T, target, path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	notADirectory := func(t *testing.T, path string) {
		writeModuleTestFile(t, path, "not a directory\n", 0o644)
	}

	rows := []struct {
		name    string
		arrange func(t *testing.T, c *k26PreflightCase)
		wantErr string
	}{
		{"modified owned module", func(t *testing.T, c *k26PreflightCase) {
			writeModuleTestFile(t, k26ModulePath(c.dir, "writer"), "user edit\n", 0o644)
			ledgerBody(t, c, moduleLedgerJSON(map[string]string{orchestratorModuleFile("writer"): k26Hash("released\n")}))
		}, "modified or not owned"},
		{"unowned module", func(t *testing.T, c *k26PreflightCase) {
			writeModuleTestFile(t, k26ModulePath(c.dir, "skills"), "user file\n", 0o644)
		}, "modified or not owned"},
		{"header-only module", func(t *testing.T, c *k26PreflightCase) {
			content := c.modules[0].content
			header := content[:strings.IndexByte(content, '\n')+1]
			writeModuleTestFile(t, k26ModulePath(c.dir, "writer"), header, 0o644)
		}, "modified or not owned"},
		{"module directory", func(t *testing.T, c *k26PreflightCase) {
			if err := os.MkdirAll(k26ModulePath(c.dir, "writer"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "not a regular file"},
		{"module symlink", func(t *testing.T, c *k26PreflightCase) {
			outside := filepath.Join(c.base, "outside.md")
			writeModuleTestFile(t, outside, c.modules[0].content, 0o644)
			link(t, outside, k26ModulePath(c.dir, "writer"))
		}, "not a regular file"},
		{"unused known module symlink", func(t *testing.T, c *k26PreflightCase) {
			outside := filepath.Join(c.base, "outside.md")
			writeModuleTestFile(t, outside, "user memory\n", 0o644)
			link(t, outside, k26ModulePath(c.dir, "memory"))
		}, "not a regular file"},
		{"ledger symlink", func(t *testing.T, c *k26PreflightCase) {
			target := filepath.Join(c.base, "ledger.json")
			writeModuleTestFile(t, target, moduleLedgerJSON(map[string]string{}), 0o644)
			link(t, target, k26LedgerPath(c.dir))
		}, "ownership ledger is not a regular file"},
		{"malformed ledger", func(t *testing.T, c *k26PreflightCase) {
			ledgerBody(t, c, "{")
		}, "decode ownership ledger"},
		{"ledger version", func(t *testing.T, c *k26PreflightCase) {
			ledgerBody(t, c, `{"version":2,"files":{}}`)
		}, "unsupported ownership ledger"},
		{"ledger unknown name", func(t *testing.T, c *k26PreflightCase) {
			ledgerBody(t, c, `{"version":1,"files":{"notes.md":"`+strings.Repeat("a", 64)+`"}}`)
		}, "invalid ownership ledger entry"},
		{"ledger bad hash", func(t *testing.T, c *k26PreflightCase) {
			ledgerBody(t, c, `{"version":1,"files":{"orchestrator-writer.md":"ABC"}}`)
		}, "invalid ownership ledger entry"},
		{"module dir symlink", func(t *testing.T, c *k26PreflightCase) {
			elsewhere := filepath.Join(c.base, "elsewhere")
			if err := os.Mkdir(elsewhere, 0o755); err != nil {
				t.Fatal(err)
			}
			link(t, elsewhere, c.dir)
		}, "not a real directory"},
		{"module parent file", func(t *testing.T, c *k26PreflightCase) {
			notADirectory(t, filepath.Join(c.configDir, "lsh"))
		}, "not a real directory"},
		{"module dir file", func(t *testing.T, c *k26PreflightCase) {
			notADirectory(t, c.dir)
		}, "not a real directory"},
		{"relative config dir", func(t *testing.T, c *k26PreflightCase) {
			c.configDir = "claude"
		}, "not absolute"},
		{"no modules", func(t *testing.T, c *k26PreflightCase) {
			c.modules = nil
		}, "no orchestrator modules"},
		{"unknown module", func(t *testing.T, c *k26PreflightCase) {
			c.modules[0].name = "notes"
			c.modules[0].file = "orchestrator-notes.md"
		}, "invalid orchestrator module"},
		{"mismatched file", func(t *testing.T, c *k26PreflightCase) {
			c.modules[0].file = c.modules[1].file
		}, "invalid orchestrator module"},
		{"empty content", func(t *testing.T, c *k26PreflightCase) {
			c.modules[0].content = " \n"
		}, "invalid orchestrator module"},
		{"duplicate module", func(t *testing.T, c *k26PreflightCase) {
			c.modules = append(c.modules, c.modules[0])
		}, "invalid orchestrator module"},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			base, configDir, dir, modules := moduleInstallFixture(t)
			c := &k26PreflightCase{base: base, configDir: configDir, dir: dir, modules: slices.Clone(modules)}
			row.arrange(t, c)

			before := snapshotModuleTree(t, c.base)
			install, err := prepareOrchestratorModuleInstall(c.configDir, c.modules)
			if err == nil || !strings.Contains(err.Error(), row.wantErr) || install != nil {
				t.Fatalf("prepare = %v, %v; want nil plan and error containing %q", install, err, row.wantErr)
			}
			if after := snapshotModuleTree(t, c.base); !reflect.DeepEqual(before, after) {
				t.Fatalf("rejected prepare changed the tree:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

func TestOrchestratorModuleInstallRetiresOnlyOwnedUnusedAfterFinalize(t *testing.T) {
	_, configDir, dir, modules := moduleInstallFixture(t)
	memory := k26ModulePath(dir, "memory")
	tracking := k26ModulePath(dir, "tracking")
	prompts := k26ModulePath(dir, "prompts")
	notes := filepath.Join(dir, "notes.md")
	ledger := k26LedgerPath(dir)

	writeModuleTestFile(t, memory, "owned old memory\n", 0o644)
	writeModuleTestFile(t, tracking, "user edited tracking\n", 0o644)
	writeModuleTestFile(t, prompts, "user prompts\n", 0o644)
	writeModuleTestFile(t, notes, "user notes\n", 0o644)
	writeModuleTestFile(t, ledger, moduleLedgerJSON(map[string]string{
		orchestratorModuleFile("memory"):       k26Hash("owned old memory\n"),
		orchestratorModuleFile("tracking"):     k26Hash("released tracking\n"),
		orchestratorModuleFile("verification"): k26Hash("already gone\n"),
	}), 0o644)

	install, err := prepareOrchestratorModuleInstall(configDir, modules)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := install.stage(); err != nil {
		t.Fatalf("stage: %v", err)
	}
	// Retirement waits for finalize.
	assertModuleFile(t, memory, "owned old memory\n", 0o644)

	if err := install.finalize(); err != nil {
		t.Fatalf("finalize: %v", err)
	}
	if _, err := os.Lstat(memory); !os.IsNotExist(err) {
		t.Fatalf("owned unused %s module survived finalize: %v", memory, err)
	}
	assertModuleFile(t, tracking, "user edited tracking\n", 0o644)
	assertModuleFile(t, prompts, "user prompts\n", 0o644)
	assertModuleFile(t, notes, "user notes\n", 0o644)
	assertModuleFile(t, ledger, moduleLedgerJSON(moduleHashes(modules)), 0o644)
}

func TestOrchestratorModuleInstallRestoreUndoesStageAndFinalize(t *testing.T) {
	t.Run("existing tree", func(t *testing.T) {
		base, configDir, dir, modules := moduleInstallFixture(t)
		writeModuleTestFile(t, filepath.Join(dir, modules[0].file), "previous release\n", 0o600)
		writeModuleTestFile(t, k26ModulePath(dir, "memory"), "owned old memory\n", 0o644)
		writeModuleTestFile(t, k26LedgerPath(dir), moduleLedgerJSON(map[string]string{
			modules[0].file:                  k26Hash("previous release\n"),
			orchestratorModuleFile("memory"): k26Hash("owned old memory\n"),
		}), 0o600)

		before := snapshotModuleTree(t, base)
		install := runModuleInstall(t, configDir, modules)
		if err := install.restore(); err != nil {
			t.Fatalf("restore: %v", err)
		}
		if after := snapshotModuleTree(t, base); !reflect.DeepEqual(before, after) {
			t.Fatalf("restore did not reinstate before-images:\nbefore %v\nafter  %v", before, after)
		}
	})

	t.Run("fresh tree", func(t *testing.T) {
		_, configDir, dir, modules := moduleInstallFixture(t)
		install := runModuleInstall(t, configDir, modules)
		if err := install.restore(); err != nil {
			t.Fatalf("restore: %v", err)
		}
		// Directories are not journaled, so only the created files go away.
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("restore left %v (%v), want an empty module directory", entries, err)
		}
	})

	t.Run("failed stage", func(t *testing.T) {
		_, configDir, dir, modules := moduleInstallFixture(t)
		owned := filepath.Join(dir, modules[0].file)
		late := filepath.Join(dir, modules[1].file)
		ledger := k26LedgerPath(dir)
		writeModuleTestFile(t, owned, "previous release\n", 0o600)
		ledgerBody := moduleLedgerJSON(map[string]string{modules[0].file: k26Hash("previous release\n")})
		writeModuleTestFile(t, ledger, ledgerBody, 0o644)

		install, err := prepareOrchestratorModuleInstall(configDir, modules)
		if err != nil {
			t.Fatalf("prepare: %v", err)
		}
		writeModuleTestFile(t, late, "user file created after preflight\n", 0o644)

		if err := install.stage(); err == nil || !strings.Contains(err.Error(), "mutation journal conflict") {
			t.Fatalf("stage = %v, want a journal conflict on %s", err, late)
		}
		if err := install.restore(); err != nil {
			t.Fatalf("restore: %v", err)
		}
		assertModuleFile(t, owned, "previous release\n", 0o600)
		assertModuleFile(t, late, "user file created after preflight\n", 0o644)
		assertModuleFile(t, ledger, ledgerBody, 0o644)
	})
}

func TestOrchestratorModuleInstallClassifiesCapturedBytes(t *testing.T) {
	const edit = "user edit inside the preflight window\n"
	writer := orchestratorModuleFile("writer")
	memory := orchestratorModuleFile("memory")
	ownedLedger := func(file string) string {
		return moduleLedgerJSON(map[string]string{file: k26Hash("previous release\n")})
	}

	rows := []struct {
		name    string
		target  func(dir string) string
		arrange func(t *testing.T, dir string, modules []orchestratorModule)
		wantErr string
	}{
		{
			name:   "owned module",
			target: func(dir string) string { return filepath.Join(dir, writer) },
			arrange: func(t *testing.T, dir string, _ []orchestratorModule) {
				writeModuleTestFile(t, filepath.Join(dir, writer), "previous release\n", 0o644)
				writeModuleTestFile(t, k26LedgerPath(dir), ownedLedger(writer), 0o644)
			},
			wantErr: "modified or not owned",
		},
		{
			name:    "absent module",
			target:  func(dir string) string { return filepath.Join(dir, writer) },
			arrange: func(*testing.T, string, []orchestratorModule) {},
			wantErr: "modified or not owned",
		},
		{
			name:   "identical module",
			target: func(dir string) string { return filepath.Join(dir, writer) },
			arrange: func(t *testing.T, dir string, modules []orchestratorModule) {
				writeModuleTestFile(t, filepath.Join(dir, modules[0].file), modules[0].content, 0o644)
			},
			wantErr: "modified or not owned",
		},
		{
			name:   "ledger",
			target: k26LedgerPath,
			arrange: func(t *testing.T, dir string, _ []orchestratorModule) {
				writeModuleTestFile(t, filepath.Join(dir, writer), "previous release\n", 0o644)
				writeModuleTestFile(t, k26LedgerPath(dir), ownedLedger(writer), 0o644)
			},
			wantErr: "changed during preflight",
		},
		{
			name:   "owned unused module",
			target: func(dir string) string { return filepath.Join(dir, memory) },
			arrange: func(t *testing.T, dir string, _ []orchestratorModule) {
				writeModuleTestFile(t, filepath.Join(dir, memory), "previous release\n", 0o644)
				writeModuleTestFile(t, k26LedgerPath(dir), ownedLedger(memory), 0o644)
			},
		},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			base, configDir, dir, modules := moduleInstallFixture(t)
			row.arrange(t, dir, modules)
			target := row.target(dir)
			content := edit
			if target == k26LedgerPath(dir) {
				content = moduleLedgerJSON(map[string]string{})
			}

			// The plan calls the observer after checking a path and before
			// the journal captures it: the edit lands inside that window.
			var edited map[string]string
			install, err := prepareObservedOrchestratorModuleInstall(configDir, modules, func(path string) {
				if path != target {
					return
				}
				writeModuleTestFile(t, target, content, 0o644)
				edited = snapshotModuleTree(t, base)
			})

			if row.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), row.wantErr) || install != nil {
					t.Fatalf("prepare plan=%t err=%v; want nil plan and error containing %q", install != nil, err, row.wantErr)
				}
				// A nil edited snapshot also means the observer never fired.
				if after := snapshotModuleTree(t, base); !reflect.DeepEqual(edited, after) {
					t.Fatalf("rejected prepare changed the edited tree:\nedited %v\nafter  %v", edited, after)
				}
				return
			}

			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			if err := install.stage(); err != nil {
				t.Fatalf("stage: %v", err)
			}
			if err := install.finalize(); err != nil {
				t.Fatalf("finalize: %v", err)
			}
			// The captured bytes are no longer the owned ones, so the edit
			// is never retired and memory drops out of the ledger.
			assertModuleFile(t, target, edit, 0o644)
			assertModuleFile(t, k26LedgerPath(dir), moduleLedgerJSON(moduleHashes(modules)), 0o644)
		})
	}
}

func TestOrchestratorModuleInstallStageRejectsEditedAdoption(t *testing.T) {
	_, configDir, dir, modules := moduleInstallFixture(t)
	adopted := filepath.Join(dir, modules[0].file)
	writeModuleTestFile(t, adopted, modules[0].content, 0o644)

	install, err := prepareOrchestratorModuleInstall(configDir, modules)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	writeModuleTestFile(t, adopted, "user edit after prepare\n", 0o644)

	if err := install.stage(); err == nil || !strings.Contains(err.Error(), "mutation journal conflict") {
		t.Fatalf("stage = %v, want a journal conflict on the edited adopted module", err)
	}
	assertModuleFile(t, adopted, "user edit after prepare\n", 0o644)
}
