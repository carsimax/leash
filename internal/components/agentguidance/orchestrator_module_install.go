package agentguidance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
)

// The module layout is what an install made before the rules and skills
// delivery wrote: one file per module under <config>/lsh/orchestrator and a
// ledger with the hash of each file it wrote. Production only ever retires it.

const orchestratorModuleLedgerName = ".lsh-orchestrator-module-ownership.json"

// orchestratorModuleNames lists every module name any release wrote, so the
// files of all of them can be recognized and retired.
var orchestratorModuleNames = []string{"delegation", "verification", "maintenance", "tracking", "memory", "writer", "prompts", "skills"}

func orchestratorModuleFile(module string) string { return "orchestrator-" + module + ".md" }

func orchestratorModuleFiles() []string {
	files := make([]string, 0, len(orchestratorModuleNames))
	for _, name := range orchestratorModuleNames {
		files = append(files, orchestratorModuleFile(name))
	}
	return files
}

func orchestratorModuleDir(configDir string) string {
	return filepath.Join(configDir, "lsh", "orchestrator")
}

// orchestratorModuleLedger is the ledger file. Field order and tags are its
// format.
type orchestratorModuleLedger struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

// moduleWrite is one module file and the bytes it should hold.
type moduleWrite struct {
	path string
	data []byte
}

// orchestratorModuleInstall is a checked plan over the module directory. It is
// built without writing anything, applied in two steps (stage, then finalize)
// and undone by restore. Every change goes through one journal, so a file the
// user edited after the plan was made is reported and left alone.
type orchestratorModuleInstall struct {
	journal    *mutationjournal.Journal
	ledgerPath string
	// ledgerExisted says a ledger file was there when the plan captured it.
	ledgerExisted bool
	// removal makes finalize remove the ledger instead of writing one.
	removal bool
	// entries is the content of the ledger finalize writes.
	entries map[string]string

	writes      []moduleWrite // absent or outdated files
	adoptions   []moduleWrite // files that already hold the wanted bytes
	retire      []string      // owned files nothing wants any more
	writeLedger bool

	staged, finalized bool
}

// prepareDesiredOrchestratorModules plans making the module directory under
// configDir hold desired, keyed by module file name. Known module files that
// desired does not name are retired when the ledger proves they are unedited
// copies. observed is called for each path after it was checked and before
// its content is captured; ownership is decided on the captured bytes.
func prepareDesiredOrchestratorModules(configDir string, desired map[string][]byte, observed func(path string)) (*orchestratorModuleInstall, error) {
	if !filepath.IsAbs(configDir) {
		return nil, fmt.Errorf("orchestrator module config directory %q is not absolute", configDir)
	}
	dir := orchestratorModuleDir(configDir)
	if err := requireRealDirectories(filepath.Dir(dir), dir); err != nil {
		return nil, err
	}

	plan := &orchestratorModuleInstall{
		journal:    mutationjournal.New(configDir),
		ledgerPath: filepath.Join(dir, orchestratorModuleLedgerName),
		entries:    map[string]string{},
	}
	owned, err := plan.captureLedger(observed)
	if err != nil {
		return nil, err
	}
	for _, file := range orchestratorModuleFiles() {
		path := filepath.Join(dir, file)
		content, err := plan.captureModule(path, file, observed)
		if err != nil {
			return nil, err
		}
		hash, inLedger := owned[file]
		isOwned := content != nil && inLedger && managedownership.Hash(content) == hash
		want, wanted := desired[file]
		if err := plan.classify(path, file, content, isOwned, want, wanted); err != nil {
			return nil, err
		}
	}
	plan.writeLedger = !plan.ledgerExisted || !maps.Equal(plan.entries, owned)
	return plan, nil
}

// prepareOrchestratorModuleRemoval plans retiring every module file the ledger
// owns, and the ledger with them.
func prepareOrchestratorModuleRemoval(configDir string) (*orchestratorModuleInstall, error) {
	plan, err := prepareDesiredOrchestratorModules(configDir, nil, func(string) {})
	if err != nil {
		return nil, err
	}
	plan.removal = true
	plan.writeLedger = plan.ledgerExisted
	return plan, nil
}

// requireRealDirectories checks the directories from the outermost in, and
// stops at the first that does not exist: nothing below it can exist either.
// A symlink is refused even when it points at a directory.
func requireRealDirectories(dirs ...string) error {
	for _, dir := range dirs {
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stat orchestrator module directory: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("orchestrator module directory %s is not a real directory", dir)
		}
	}
	return nil
}

// captureLedger reads and validates the ledger, captures it in the journal and
// returns its entries. The captured bytes must say what the read said, or
// ownership would be judged against a ledger the journal does not hold.
func (p *orchestratorModuleInstall) captureLedger(observed func(path string)) (map[string]string, error) {
	ledger, existed, err := managedownership.Read[orchestratorModuleLedger](p.ledgerPath, orchestratorModuleFiles())
	if err != nil {
		return nil, err
	}
	observed(p.ledgerPath)
	captured, err := captureFile(p.journal, p.ledgerPath)
	if err != nil {
		return nil, fmt.Errorf("capture orchestrator module ledger: %w", err)
	}
	if !sameLedger(captured, existed, ledger) {
		return nil, fmt.Errorf("orchestrator module ledger %s changed during preflight", p.ledgerPath)
	}
	p.ledgerExisted = existed
	return ledger.Files, nil
}

func sameLedger(captured []byte, existed bool, read orchestratorModuleLedger) bool {
	if captured == nil || !existed {
		return captured == nil && !existed
	}
	var held orchestratorModuleLedger
	if err := json.Unmarshal(captured, &held); err != nil {
		return false
	}
	return held.Version == read.Version && maps.Equal(held.Files, read.Files)
}

// captureModule checks that a module path is absent or a regular file and
// returns its captured content, nil when absent.
func (p *orchestratorModuleInstall) captureModule(path, file string, observed func(path string)) ([]byte, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("stat orchestrator module: %w", err)
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("orchestrator module %s is not a regular file", path)
	}
	observed(path)
	content, err := captureFile(p.journal, path)
	if err != nil {
		return nil, fmt.Errorf("capture orchestrator module %s: %w", file, err)
	}
	return content, nil
}

// classify records what the plan does with one module file. content is nil
// for an absent file.
func (p *orchestratorModuleInstall) classify(path, file string, content []byte, owned bool, want []byte, wanted bool) error {
	if !wanted {
		if owned {
			p.retire = append(p.retire, path)
		}
		return nil
	}
	identical := content != nil && bytes.Equal(content, want)
	if content != nil && !owned && !identical {
		return fmt.Errorf("orchestrator module %s is modified or not owned by lsh", path)
	}
	p.entries[file] = managedownership.Hash(want)
	if identical {
		p.adoptions = append(p.adoptions, moduleWrite{path: path, data: want})
	} else {
		p.writes = append(p.writes, moduleWrite{path: path, data: want})
	}
	return nil
}

// captureFile records the before-image of path in journal and returns it: nil
// for an absent file, a non-nil slice otherwise.
func captureFile(journal *mutationjournal.Journal, path string) ([]byte, error) {
	if err := journal.Capture(path); err != nil {
		return nil, err
	}
	before := journal.OwnedFile(path, "", false, false).Before
	if before == nil {
		return nil, nil
	}
	return append([]byte{}, *before...), nil
}

// stage writes the module files. Adopted files are written again with their
// own bytes, which changes nothing and makes the journal refuse one that was
// edited since the plan. Retired files and the ledger wait for finalize.
func (p *orchestratorModuleInstall) stage() error {
	if p.staged {
		return errors.New("orchestrator modules already staged")
	}
	p.staged = true
	for _, group := range [][]moduleWrite{p.writes, p.adoptions} {
		for _, module := range group {
			if _, err := p.journal.WriteWithMode(module.path, module.data, promptFileMode); err != nil {
				return fmt.Errorf("stage orchestrator module: %w", err)
			}
		}
	}
	return nil
}

// finalize removes the retired files and then settles the ledger.
func (p *orchestratorModuleInstall) finalize() error {
	if !p.staged || p.finalized {
		return errors.New("orchestrator modules finalize requires one prior stage")
	}
	p.finalized = true
	for _, path := range p.retire {
		if _, err := p.journal.Remove(path); err != nil {
			return fmt.Errorf("retire orchestrator module: %w", err)
		}
	}
	if !p.writeLedger {
		return nil
	}
	if p.removal {
		if _, err := p.journal.Remove(p.ledgerPath); err != nil {
			return fmt.Errorf("remove orchestrator module ledger: %w", err)
		}
		return nil
	}
	data, err := json.MarshalIndent(orchestratorModuleLedger{Version: managedownership.Version, Files: p.entries}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode orchestrator module ledger: %w", err)
	}
	if _, err := p.journal.WriteWithMode(p.ledgerPath, append(data, '\n'), promptFileMode); err != nil {
		return fmt.Errorf("write orchestrator module ledger: %w", err)
	}
	return nil
}

// restore puts back everything stage and finalize changed.
func (p *orchestratorModuleInstall) restore() error {
	return p.journal.Restore()
}

// changes reports whether applying the plan alters the disk.
func (p *orchestratorModuleInstall) changes() bool {
	return len(p.writes) > 0 || len(p.retire) > 0 || p.writeLedger
}

// plannedFiles lists every path the plan covers, changed or not: writes,
// adoptions, retirements and the ledger.
func (p *orchestratorModuleInstall) plannedFiles() []string {
	var files []string
	for _, group := range [][]moduleWrite{p.writes, p.adoptions} {
		for _, module := range group {
			files = append(files, module.path)
		}
	}
	files = append(files, p.retire...)
	return append(files, p.ledgerPath)
}

// removedFiles lists what a finished removal plan deleted.
func (p *orchestratorModuleInstall) removedFiles() []string {
	files := append([]string{}, p.retire...)
	if p.writeLedger {
		files = append(files, p.ledgerPath)
	}
	return files
}
