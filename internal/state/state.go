package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const stateDir = ".lsh"
const stateFile = "state.json"

// ClaudePhaseAssignmentState is the JSON-serialisable form of a Claude
// subagent model+effort assignment. Empty Effort means Claude Code default.
type ClaudePhaseAssignmentState struct {
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
}

// InstallState holds the persisted user selections from the last install run.
type InstallState struct {
	InstalledAgents        []string            `json:"installed_agents"`
	InstalledBinaryVersion string              `json:"installed_binary_version,omitempty"`
	ManagedAssetDigest     string              `json:"managed_asset_digest,omitempty"`
	SelectionConfigured    bool                `json:"selection_configured,omitempty"`
	Components             []model.ComponentID `json:"components,omitempty"`
	Skills                 []model.SkillID     `json:"skills,omitempty"`
	Preset                 model.PresetID      `json:"preset,omitempty"`
	SDDMode                model.SDDModeID     `json:"sdd_mode,omitempty"`
	StrictTDD              bool                `json:"-"` // decoded only for legacy compatibility; never persisted or used for routing
	// CommunityTools records optional tools explicitly selected in the lsh
	// installer. Configured distinguishes a completed empty selection from legacy
	// state files that predate persistence of this choice.
	CommunityTools           []string `json:"community_tools,omitempty"`
	CommunityToolsConfigured bool     `json:"community_tools_configured,omitempty"`

	// ClaudeModelAssignments maps SDD phase names (e.g. "sdd-explore") to a
	// Claude model alias ("fable", "opus", "sonnet", "haiku"). Persisted so that
	// `lsh sync` preserves the user's model choices instead of falling
	// back to the "balanced" preset every time.
	ClaudeModelAssignments map[string]string `json:"claude_model_assignments,omitempty"`

	// ClaudePhaseAssignments maps SDD phase names to Claude model+effort assignments.
	// It supersedes ClaudeModelAssignments while preserving backward compatibility.
	ClaudePhaseAssignments map[string]ClaudePhaseAssignmentState `json:"claude_phase_assignments,omitempty"`

	// Persona records the installed persona. Only "neutral" is written now;
	// the retired "gentleman" and "custom" values still decode and normalize
	// to neutral. Empty for state files written before persona persistence was
	// added — callers fall back to PersonaNeutral in that case.
	Persona string `json:"persona,omitempty"`
	// PersonaPresent distinguishes an omitted legacy field from an explicit
	// empty persona, which must fail closed during sync validation.
	PersonaPresent bool `json:"-"`

	// LastUpdateCheck records the last time a successful remote update check was
	// performed. Used by the cooldown gate (UpdateCheckTTL = 6h) to avoid
	// hitting the GitHub API on every launch. Nil = never checked, so the
	// check will always run on first launch (safe back-compat for existing
	// state files that lack the field entirely).
	LastUpdateCheck *time.Time `json:"last_update_check,omitempty"`

	// PendingSync is a legacy flag from the removed lsh self-upgrade. It is
	// no longer set or acted on, but is preserved so existing state files
	// round-trip unchanged. Omitted from JSON when false.
	PendingSync bool `json:"pending_sync,omitempty"`

	// RDDMode is the global, user-owned receipt-driven-development kill switch
	// ("on"|"off"). It lives in uncommitted user state precisely so that no
	// repository can ship, share, or force a review policy onto a clone.
	// Empty means the user never expressed a preference, which preserves the
	// historical enabled behavior for state files that predate the switch.
	// The value is deliberately kept as a plain string: reviewtransaction owns
	// validation and fails closed on anything it does not recognise.
	RDDMode string `json:"rdd_mode,omitempty"`

	// OrchestratorMode records an explicit choice of the Claude orchestrator
	// workflow. Full delegation (every mutation goes to a bounded writer) is
	// the only mode, so empty and "full-delegation" mean the same thing. A
	// "organic" value written by an older release is still read and means full
	// delegation too; it is never an error.
	OrchestratorMode string `json:"orchestrator_mode,omitempty"`

	// RDDModeRecordedAt is the candidate cutoff for the global mode. Re-enabling
	// must only affect future candidates, so the moment the current value was
	// recorded is authority, not a cosmetic audit field. Nil for state files
	// written before the switch existed.
	RDDModeRecordedAt *time.Time `json:"rdd_mode_recorded_at,omitempty"`

	// LastSyncedAt records when this home directory last completed a
	// successful sync. Nil for state files written before this field was added.
	LastSyncedAt *time.Time `json:"last_synced_at,omitempty"`
}

// UnmarshalJSON preserves whether the persisted persona field was present.
// The value itself is still decoded into the public InstallState field.
func (s *InstallState) UnmarshalJSON(data []byte) error {
	type plainInstallState InstallState
	var decoded plainInstallState
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("state file must contain a JSON object, not null; restore a valid state file from a backup that keeps your intended persona and installation settings, then retry")
	}
	if err := rejectAmbiguousPersonaKeys(data); err != nil {
		return err
	}

	*s = InstallState(decoded)
	if legacy, ok := fields["strict_tdd"]; ok {
		if err := json.Unmarshal(legacy, &s.StrictTDD); err != nil {
			return err
		}
	}
	_, s.PersonaPresent = fields["persona"]
	return nil
}

// rejectAmbiguousPersonaKeys refuses top-level keys that the case-insensitive
// struct decoder would collapse into Persona, so presence and value cannot
// disagree. Keys are compared after JSON unescaping.
func rejectAmbiguousPersonaKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return err
	}
	seen := false
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, _ := token.(string)
		if strings.EqualFold(key, "persona") {
			if key != "persona" {
				return fmt.Errorf("state file key %q must be spelled %q; rename it and retry", key, "persona")
			}
			if seen {
				return fmt.Errorf("state file has duplicate %q keys; keep exactly one and retry", "persona")
			}
			seen = true
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
	}
	return nil
}

// Path returns the absolute path to the state file for the given home directory.
func Path(homeDir string) string {
	return filepath.Join(Dir(homeDir), stateFile)
}

// Read reads and unmarshals the state file from the given home directory.
// Returns an error if the file does not exist or cannot be decoded.
func Read(homeDir string) (InstallState, error) {
	data, err := os.ReadFile(Path(homeDir))
	if err != nil {
		return InstallState{}, err
	}
	var s InstallState
	if err := json.Unmarshal(data, &s); err != nil {
		return InstallState{}, err
	}
	s.Components = knownComponents(s.Components)
	return s, nil
}

// KnownComponentIDs returns the component IDs Read keeps: every catalog
// component plus legacy "sdd" and the retired "gga" and "context7", which stays readable so
// the one-shot cleanup of its files can see that the state still lists it
// (see DropRetiredComponents). It is a literal (not catalog.MVPComponents)
// because catalog's tests would form an import cycle; a parity test guards it.
func KnownComponentIDs() []model.ComponentID {
	return []model.ComponentID{
		model.ComponentEngram, model.ComponentSDD, model.ComponentSkills,
		model.ComponentPersona, model.ComponentPermission, model.ComponentGGA, model.ComponentContext7,
	}
}

// knownComponents drops component IDs retired since the state was written
// (e.g. opencode-gentle-logo); legacy "sdd" is kept for historical restore.
func knownComponents(components []model.ComponentID) []model.ComponentID {
	if components == nil {
		return nil
	}
	known := map[model.ComponentID]bool{}
	for _, c := range KnownComponentIDs() {
		known[c] = true
	}
	kept := make([]model.ComponentID, 0, len(components))
	for _, c := range components {
		if known[c] {
			kept = append(kept, c)
		}
	}
	return kept
}

func (s *InstallState) SetSelection(selection model.Selection) {
	s.SelectionConfigured = true
	s.Components = activeComponents(selection.Components)
	s.Skills = append([]model.SkillID(nil), selection.Skills...)
	s.Preset, s.SDDMode, s.StrictTDD = selection.Preset, "", false
}

func (s InstallState) RestoreSelection(selection *model.Selection) {
	if !s.SelectionConfigured {
		return
	}
	selection.Components = activeComponents(s.Components)
	selection.Skills = append([]model.SkillID(nil), s.Skills...)
	selection.Preset, selection.SDDMode, selection.StrictTDD = s.Preset, "", false
}

// activeComponents preserves the persisted legacy value for decoding and
// historical restore while keeping it out of current install/sync selections.
// Retired components are dropped here too: the cleanup runs from the state
// listing them, never from the selection.
func activeComponents(components []model.ComponentID) []model.ComponentID {
	var active []model.ComponentID
	for _, component := range components {
		if component != model.ComponentSDD && !IsRetiredComponent(component) {
			active = append(active, component)
		}
	}
	return active
}

// IsRetiredComponent reports whether id is a component leash no longer
// installs but whose managed files are removed once, when a state still lists
// it.
func IsRetiredComponent(id model.ComponentID) bool {
	return id == model.ComponentGGA || id == model.ComponentContext7
}

// ListsComponent reports whether the persisted selection still lists id.
func (s InstallState) ListsComponent(id model.ComponentID) bool {
	for _, c := range s.Components {
		if c == id {
			return true
		}
	}
	return false
}

// DropRetiredComponents removes retired component IDs from the persisted
// selection. Callers run it only after the cleanup of their files succeeded,
// which makes that cleanup a one-shot.
func (s *InstallState) DropRetiredComponents() {
	s.Components = slices.DeleteFunc(slices.Clone(s.Components), IsRetiredComponent)
}

// MergeAgents returns a new InstallState that combines existing with the
// provided newAgents. The new agents are appended to existing.InstalledAgents
// with deduplication. All other persisted selections, including community
// tools, model assignments, and persona, are preserved from existing.
//
// This is the correct operation for an incremental `--agent X` install: the
// caller loads the persisted state, calls MergeAgents, and writes the result
// back. A full TUI install should use Write directly so that the TUI selection
// is the source of truth.
func MergeAgents(existing InstallState, newAgents []string) InstallState {
	seen := make(map[string]struct{}, len(existing.InstalledAgents))
	merged := make([]string, 0, len(existing.InstalledAgents)+len(newAgents))

	for _, a := range existing.InstalledAgents {
		if _, ok := seen[a]; !ok {
			seen[a] = struct{}{}
			merged = append(merged, a)
		}
	}
	for _, a := range newAgents {
		if _, ok := seen[a]; !ok {
			seen[a] = struct{}{}
			merged = append(merged, a)
		}
	}

	return InstallState{
		InstalledAgents:          merged,
		InstalledBinaryVersion:   existing.InstalledBinaryVersion,
		ManagedAssetDigest:       existing.ManagedAssetDigest,
		SelectionConfigured:      existing.SelectionConfigured,
		Components:               existing.Components,
		Skills:                   existing.Skills,
		Preset:                   existing.Preset,
		SDDMode:                  existing.SDDMode,
		StrictTDD:                false,
		CommunityTools:           existing.CommunityTools,
		CommunityToolsConfigured: existing.CommunityToolsConfigured,
		ClaudeModelAssignments:   existing.ClaudeModelAssignments,
		ClaudePhaseAssignments:   existing.ClaudePhaseAssignments,
		Persona:                  existing.Persona,
		PersonaPresent:           existing.PersonaPresent,
		LastUpdateCheck:          existing.LastUpdateCheck,
		PendingSync:              existing.PendingSync,
		RDDMode:                  existing.RDDMode,
		RDDModeRecordedAt:        existing.RDDModeRecordedAt,

		LastSyncedAt: existing.LastSyncedAt,
	}
}

// Write persists the full install state to disk under the given home directory.
// It creates the .lsh directory if it does not already exist.
func Write(homeDir string, s InstallState) error {
	dir := Dir(homeDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := marshal(s)
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(Path(homeDir), data, 0o644)
	return err
}

// WriteReconciled persists install state and treats an atomic-write error as
// successful when the requested bytes are visible on disk after the error.
func WriteReconciled(homeDir string, s InstallState) error {
	err := Write(homeDir, s)
	if err == nil {
		return nil
	}

	data, marshalErr := marshal(s)
	if marshalErr == nil {
		if visible, readErr := os.ReadFile(Path(homeDir)); readErr == nil && bytes.Equal(visible, data) {
			log.Printf("state: write returned %v but requested state is visible; treating persistence as successful", err)
			return nil
		}
	}
	return err
}

func marshal(s InstallState) ([]byte, error) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// OrchestratorModeFullDelegation is the only orchestrator workflow mode.
const OrchestratorModeFullDelegation = "full-delegation"

// EffectiveOrchestratorMode is always full delegation. Whatever is stored,
// including the retired "organic" value of older releases, resolves to it, so
// an old state file loads without error.
func (s InstallState) EffectiveOrchestratorMode() string {
	return OrchestratorModeFullDelegation
}
