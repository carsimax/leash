package reviewassets

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// NativeAgentManifest lists, per runtime, the agent files lsh ships, in the
// order they are written. It is an explicit list: the embedded agents
// directory is never enumerated.
var NativeAgentManifest = map[model.AgentID][]string{
	model.AgentClaudeCode: {"lsh-explore.md", "lsh-fix.md", "lsh-verify.md", "lsh-work.md", "lsh-judge-a.md", "lsh-judge-b.md"},
}

// retiredNativeAgents lists agent files earlier installs wrote and this one
// removes while they are still the recorded, unmodified copies.
var retiredNativeAgents = map[model.AgentID][]string{
	model.AgentClaudeCode: {"review-readability.md", "review-refuter.md", "review-reliability.md", "review-resilience.md", "review-risk.md"},
}

// InstallOptions selects how the agents are rendered and whether the themes
// are installed with them.
type InstallOptions struct {
	ClaudeModelAssignments    map[string]model.ClaudeModelAlias
	ClaudePhaseAssignments    map[string]model.ClaudePhaseAssignment
	CodeGraphGuidanceMarkdown string
	SkipThemes                bool
}

// InstallResult reports what an install did. Files holds the paths written
// or removed, in order; Skipped holds the agent files left alone because
// lsh does not own them.
type InstallResult struct {
	Changed bool
	Files   []string
	Skipped []string
}

// NativeAgentsSupported reports whether lsh ships agents for agent.
func NativeAgentsSupported(agent model.AgentID) bool {
	_, ok := NativeAgentManifest[agent]
	return ok
}

// NativeAgentFileNames returns a fresh list of every agent file name lsh may
// have written for agent: the shipped ones, then the retired ones.
func NativeAgentFileNames(agent model.AgentID) []string {
	names := append([]string(nil), NativeAgentManifest[agent]...)
	return append(names, retiredNativeAgents[agent]...)
}

// InstallNativeAgents renders the agents of the adapter's runtime into its
// agents directory, then installs the themes unless opts says otherwise.
//
// A file is written only when it is absent or still the copy the ownership
// ledger recorded; any other existing file is the user's and is reported in
// Skipped. Once writing has started, a failure undoes every change of this
// call.
func InstallNativeAgents(home string, adapter agents.Adapter, opts InstallOptions) (InstallResult, error) {
	agent := adapter.Agent()
	names, supported := NativeAgentManifest[agent]
	if !supported {
		return InstallResult{}, fmt.Errorf("unsupported native agent runtime: %s", agent)
	}
	dir := adapter.SubAgentsDir(home)
	if dir == "" {
		return InstallResult{}, errors.New("empty native agents directory")
	}
	rendered := make(map[string]string, len(names))
	for _, name := range names {
		content, err := renderNativeAgent(adapter, name, opts)
		if err != nil {
			return InstallResult{}, err
		}
		rendered[name] = content
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create native agents directory: %w", err)
	}

	run := &agentInstall{dir: dir, journal: mutationjournal.New(dir)}
	if err := run.loadLedger(NativeAgentFileNames(agent)); err != nil {
		return InstallResult{}, err
	}
	if err := run.examine(names); err != nil {
		return InstallResult{Skipped: run.result.Skipped}, err
	}
	if err := run.apply(names, rendered, retiredNativeAgents[agent], home, adapter, opts); err != nil {
		if restoreErr := run.journal.Restore(); restoreErr != nil {
			err = errors.Join(err, restoreErr)
		}
		return InstallResult{Skipped: run.result.Skipped}, err
	}
	return run.result, nil
}

// agentInstall is the state of one InstallNativeAgents call.
type agentInstall struct {
	dir     string
	journal *mutationjournal.Journal

	ledger        ownershipLedger
	ledgerExisted bool
	ledgerChanged bool

	// current holds the bytes of each shipped agent file that exists and is
	// owned; skipped marks the existing ones that are not.
	current map[string][]byte
	skipped map[string]bool

	result InstallResult
}

func (run *agentInstall) path(name string) string {
	return filepath.Join(run.dir, name)
}

// loadLedger captures and reads the ownership ledger. Nothing is examined or
// written when it is invalid.
func (run *agentInstall) loadLedger(allowed []string) error {
	path := run.path(OwnershipLedgerFilename)
	if err := run.journal.Capture(path); err != nil {
		return fmt.Errorf("capture ownership ledger: %w", err)
	}
	ledger, existed, err := managedownership.Read[ownershipLedger](path, allowed)
	if err != nil {
		return err
	}
	run.ledger, run.ledgerExisted = ledger, existed
	return nil
}

// examine captures every shipped agent path and sorts the existing files into
// owned and skipped. It changes nothing on disk.
func (run *agentInstall) examine(names []string) error {
	run.current = make(map[string][]byte, len(names))
	run.skipped = make(map[string]bool, len(names))
	for _, name := range names {
		data, exists, err := run.captureAndProbe(name, "capture native agent")
		if err != nil {
			return err
		}
		switch {
		case !exists:
		case run.ledger.owns(name, data):
			run.current[name] = data
		default:
			run.skipped[name] = true
			run.result.Skipped = append(run.result.Skipped, run.path(name))
		}
	}
	return nil
}

func (run *agentInstall) captureAndProbe(name, captureLabel string) ([]byte, bool, error) {
	path := run.path(name)
	if err := run.journal.Validate(path); err != nil {
		return nil, false, err
	}
	if err := run.journal.Capture(path); err != nil {
		return nil, false, fmt.Errorf("%s %s: %w", captureLabel, name, err)
	}
	return probeFile(path)
}

// apply is the write phase. The caller restores the journal when it fails.
func (run *agentInstall) apply(names []string, rendered map[string]string, retired []string, home string, adapter agents.Adapter, opts InstallOptions) error {
	for _, name := range names {
		if run.skipped[name] {
			continue
		}
		if err := run.writeAgent(name, []byte(rendered[name])); err != nil {
			return err
		}
	}
	for _, name := range retired {
		if err := run.retireAgent(name); err != nil {
			return err
		}
	}
	if err := run.saveLedger(); err != nil {
		return err
	}
	if opts.SkipThemes {
		return nil
	}
	themes, err := InstallThemes(home, adapter)
	if err != nil {
		return err
	}
	run.result.Changed = run.result.Changed || themes.Changed
	run.result.Files = append(run.result.Files, themes.Files...)
	return nil
}

// writeAgent brings an absent or owned agent file to content and records the
// hash of what is then on disk.
func (run *agentInstall) writeAgent(name string, content []byte) error {
	path := run.path(name)
	if current, exists := run.current[name]; !exists || !bytes.Equal(current, content) {
		if _, err := run.journal.WriteWithMode(path, content, 0o644); err != nil {
			return fmt.Errorf("write native agent %s: %w", name, err)
		}
		run.changed(path)
	}
	installed, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read installed agent %s: %w", name, err)
	}
	if !bytes.Equal(installed, content) {
		return fmt.Errorf("native agent changed after write: %s", path)
	}
	if hash := managedownership.Hash(installed); run.ledger.Files[name] != hash {
		run.ledger.Files[name] = hash
		run.ledgerChanged = true
	}
	return nil
}

// retireAgent forgets a retired agent the ledger records and removes its
// file when that is still the recorded copy. An edited copy stays as a user
// file; a retired name without an entry was never ours to remove.
func (run *agentInstall) retireAgent(name string) error {
	if _, recorded := run.ledger.Files[name]; !recorded {
		return nil
	}
	data, exists, err := run.captureAndProbe(name, "capture retired native agent")
	if err != nil {
		return err
	}
	if exists && run.ledger.owns(name, data) {
		if _, err := run.journal.Remove(run.path(name)); err != nil {
			return fmt.Errorf("remove retired native agent %s: %w", name, err)
		}
		run.changed(run.path(name))
	}
	delete(run.ledger.Files, name)
	run.ledgerChanged = true
	return nil
}

// saveLedger writes the ledger back when an entry changed. A ledger left
// without entries is removed instead of kept as an empty file.
func (run *agentInstall) saveLedger() error {
	if !run.ledgerChanged {
		return nil
	}
	path := run.path(OwnershipLedgerFilename)
	if len(run.ledger.Files) == 0 && run.ledgerExisted {
		if _, err := run.journal.Remove(path); err != nil {
			return fmt.Errorf("remove ownership ledger: %w", err)
		}
		run.changed(path)
		return nil
	}
	data, err := run.ledger.encode()
	if err != nil {
		return fmt.Errorf("encode ownership ledger: %w", err)
	}
	if _, err := run.journal.WriteWithMode(path, data, 0o644); err != nil {
		return fmt.Errorf("write ownership ledger: %w", err)
	}
	run.changed(path)
	return nil
}

func (run *agentInstall) changed(path string) {
	run.result.Changed = true
	run.result.Files = append(run.result.Files, path)
}
