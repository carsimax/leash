package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// OrchestratorModeFullDelegation is the only orchestrator mode in effect.
const OrchestratorModeFullDelegation = "full-delegation"

const (
	personaKey   = "persona"
	strictTDDKey = "strict_tdd"
)

// ClaudePhaseAssignmentState is the persisted model choice of one phase.
type ClaudePhaseAssignmentState struct {
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
}

// InstallState is the content of state.json. Field order is the order of the
// members in the written file.
type InstallState struct {
	InstalledAgents          []string                              `json:"installed_agents"`
	InstalledBinaryVersion   string                                `json:"installed_binary_version,omitempty"`
	ManagedAssetDigest       string                                `json:"managed_asset_digest,omitempty"`
	SelectionConfigured      bool                                  `json:"selection_configured,omitempty"`
	Components               []model.ComponentID                   `json:"components,omitempty"`
	Skills                   []model.SkillID                       `json:"skills,omitempty"`
	Preset                   model.PresetID                        `json:"preset,omitempty"`
	SDDMode                  model.SDDModeID                       `json:"sdd_mode,omitempty"`
	StrictTDD                bool                                  `json:"-"`
	CommunityTools           []string                              `json:"community_tools,omitempty"`
	CommunityToolsConfigured bool                                  `json:"community_tools_configured,omitempty"`
	ClaudeModelAssignments   map[string]string                     `json:"claude_model_assignments,omitempty"`
	ClaudePhaseAssignments   map[string]ClaudePhaseAssignmentState `json:"claude_phase_assignments,omitempty"`
	Persona                  string                                `json:"persona,omitempty"`
	PersonaPresent           bool                                  `json:"-"`
	LastUpdateCheck          *time.Time                            `json:"last_update_check,omitempty"`
	PendingSync              bool                                  `json:"pending_sync,omitempty"`
	RDDMode                  string                                `json:"rdd_mode,omitempty"`
	OrchestratorMode         string                                `json:"orchestrator_mode,omitempty"`
	RDDModeRecordedAt        *time.Time                            `json:"rdd_mode_recorded_at,omitempty"`
	LastSyncedAt             *time.Time                            `json:"last_synced_at,omitempty"`
}

// installStateFields has InstallState's fields and tags without its methods,
// so decoding into it uses the standard rules.
type installStateFields InstallState

// UnmarshalJSON decodes one state document. It replaces the receiver, rejects
// a null document and ambiguous persona keys, and fills the two fields that
// have no tag: PersonaPresent and the legacy StrictTDD.
func (s *InstallState) UnmarshalJSON(data []byte) error {
	var fields installStateFields
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("state file must contain a JSON object, not null; restore a valid state file from a backup that keeps your intended persona and installation settings, then retry")
	}

	// The document is a valid JSON object here, so the token walk cannot fail.
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return err
	}
	personaSeen := false
	var strictTDD json.RawMessage
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := token.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		switch {
		case key == strictTDDKey:
			strictTDD = value
		case key == personaKey:
			if personaSeen {
				return fmt.Errorf("state file has duplicate %q keys; keep exactly one and retry", personaKey)
			}
			personaSeen = true
		case strings.EqualFold(key, personaKey):
			return fmt.Errorf("state file key %q must be spelled %q; rename it and retry", key, personaKey)
		}
	}

	*s = InstallState(fields)
	s.PersonaPresent = personaSeen
	if strictTDD != nil {
		return json.Unmarshal(strictTDD, &s.StrictTDD)
	}
	return nil
}

// selectableComponents returns ids without the legacy and retired ones, or
// nil when none remain.
func selectableComponents(ids []model.ComponentID) []model.ComponentID {
	var kept []model.ComponentID
	for _, id := range ids {
		if id == model.ComponentSDD || IsRetiredComponent(id) {
			continue
		}
		kept = append(kept, id)
	}
	return kept
}

func copySkills(skills []model.SkillID) []model.SkillID {
	if len(skills) == 0 {
		return nil
	}
	return append([]model.SkillID(nil), skills...)
}

// SetSelection records the user's selection. SDD mode and strict TDD are
// retired and always cleared.
func (s *InstallState) SetSelection(selection model.Selection) {
	s.SelectionConfigured = true
	s.Components = selectableComponents(selection.Components)
	s.Skills = copySkills(selection.Skills)
	s.Preset = selection.Preset
	s.SDDMode = ""
	s.StrictTDD = false
}

// RestoreSelection copies a recorded selection into selection. It does
// nothing when no selection was recorded.
func (s InstallState) RestoreSelection(selection *model.Selection) {
	if !s.SelectionConfigured {
		return
	}
	selection.Components = selectableComponents(s.Components)
	selection.Skills = copySkills(s.Skills)
	selection.Preset = s.Preset
	selection.SDDMode = ""
	selection.StrictTDD = false
}

// ListsComponent reports whether Components contains id.
func (s InstallState) ListsComponent(id model.ComponentID) bool {
	for _, component := range s.Components {
		if component == id {
			return true
		}
	}
	return false
}

// DropRetiredComponents replaces Components with a copy that lacks the
// retired IDs. Nil stays nil.
func (s *InstallState) DropRetiredComponents() {
	if s.Components == nil {
		return
	}
	kept := make([]model.ComponentID, 0, len(s.Components))
	for _, id := range s.Components {
		if !IsRetiredComponent(id) {
			kept = append(kept, id)
		}
	}
	s.Components = kept
}

// EffectiveOrchestratorMode returns the mode in effect, which no longer
// depends on the stored value.
func (s InstallState) EffectiveOrchestratorMode() string {
	return OrchestratorModeFullDelegation
}

// KnownComponentIDs lists the component IDs Read keeps: the catalog's
// components plus the legacy IDs. It is a literal list because importing the
// catalog here would create an import cycle.
func KnownComponentIDs() []model.ComponentID {
	return []model.ComponentID{
		model.ComponentEngram,
		model.ComponentSDD,
		model.ComponentSkills,
		model.ComponentPersona,
		model.ComponentPermission,
		model.ComponentGGA,
		model.ComponentContext7,
	}
}

// IsRetiredComponent reports whether id names a removed component that Read
// still keeps so a one-time cleanup can see it.
func IsRetiredComponent(id model.ComponentID) bool {
	return id == model.ComponentGGA || id == model.ComponentContext7
}

// Read loads state.json. A missing file gives the file-system error itself.
// Unknown component IDs are dropped in memory; the file is never rewritten.
func Read(homeDir string) (InstallState, error) {
	data, err := os.ReadFile(Path(homeDir))
	if err != nil {
		return InstallState{}, err
	}
	var s InstallState
	if err := json.Unmarshal(data, &s); err != nil {
		return InstallState{}, err
	}
	if s.Components != nil {
		known := KnownComponentIDs()
		kept := make([]model.ComponentID, 0, len(s.Components))
		for _, id := range s.Components {
			for _, knownID := range known {
				if id == knownID {
					kept = append(kept, id)
					break
				}
			}
		}
		s.Components = kept
	}
	return s, nil
}

// encodeDocument serializes v the way every JSON file of this package is
// written: two-space indentation and one trailing newline.
func encodeDocument(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// writeDocument creates the state folder and atomically replaces path with
// the serialized form of v.
func writeDocument(homeDir, path string, v any) error {
	if err := os.MkdirAll(Dir(homeDir), dirMode); err != nil {
		return err
	}
	data, err := encodeDocument(v)
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(path, data, fileMode)
	return err
}

// Write replaces state.json with s. Identical bytes leave the file untouched.
func Write(homeDir string, s InstallState) error {
	return writeDocument(homeDir, Path(homeDir), s)
}

// WriteReconciled writes s and treats a failed write as successful when the
// file already holds exactly the requested bytes.
func WriteReconciled(homeDir string, s InstallState) error {
	writeErr := Write(homeDir, s)
	if writeErr == nil {
		return nil
	}
	want, err := encodeDocument(s)
	if err != nil {
		return writeErr
	}
	got, err := os.ReadFile(Path(homeDir))
	if err != nil || !bytes.Equal(got, want) {
		return writeErr
	}
	log.Printf("state: write returned %v but requested state is visible; treating persistence as successful", writeErr)
	return nil
}

// MergeAgents returns existing with newAgents added to its agent list, each
// name once and in first-seen order. OrchestratorMode and StrictTDD are not
// carried over.
func MergeAgents(existing InstallState, newAgents []string) InstallState {
	seen := make(map[string]struct{}, len(existing.InstalledAgents)+len(newAgents))
	agents := make([]string, 0, len(existing.InstalledAgents)+len(newAgents))
	for _, list := range [][]string{existing.InstalledAgents, newAgents} {
		for _, agent := range list {
			if _, dup := seen[agent]; dup {
				continue
			}
			seen[agent] = struct{}{}
			agents = append(agents, agent)
		}
	}
	merged := existing
	merged.InstalledAgents = agents
	merged.StrictTDD = false
	merged.OrchestratorMode = ""
	return merged
}
