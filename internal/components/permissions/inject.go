// Package permissions seeds a safe permission policy into Claude Code's
// settings file and repairs what earlier releases wrote there. Lists and
// modes the user already has stay the user's.
package permissions

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	permissionsKey = "permissions"
	modeKey        = "defaultMode"
	denyKey        = "deny"
	askKey         = "ask"

	legacyMode       = "bypassPermissions"
	settingsFileMode = 0o644
)

// claudeCodeOverlayJSON is the default policy document.
var claudeCodeOverlayJSON = []byte(`{
  "permissions": {
    "defaultMode": "auto",
    "deny": [
      "Bash(rm -rf /)",
      "Bash(sudo rm -rf /)",
      "Bash(rm -rf ~)",
      "Bash(sudo rm -rf ~)"
    ],
    "ask": [
      "Read(.env)",
      "Read(.env.*)",
      "Edit(.env)",
      "Edit(.env.*)",
      "Read(~/.ssh/**)",
      "Edit(~/.ssh/**)",
      "Read(~/.credentials/**)",
      "Edit(~/.credentials/**)",
      "Read(~/Library/Keychains/**)",
      "Edit(~/Library/Keychains/**)",
      "Read(~/.aws/credentials)",
      "Edit(~/.aws/credentials)",
      "Read(~/.config/gh/hosts.yml)",
      "Edit(~/.config/gh/hosts.yml)",
      "Read(**/*.pem)",
      "Edit(**/*.pem)",
      "Read(**/*.key)",
      "Edit(**/*.key)",
      "Read(**/secrets/*)",
      "Edit(**/secrets/*)"
    ]
  }
}
`)

// anchoredRules maps each rule spelling earlier releases wrote relative to
// the working directory to its home-anchored replacement.
var anchoredRules = map[string]string{
	"Read(.ssh/*)":               "Read(~/.ssh/**)",
	"Edit(.ssh/*)":               "Edit(~/.ssh/**)",
	"Read(.credentials/*)":       "Read(~/.credentials/**)",
	"Edit(.credentials/*)":       "Edit(~/.credentials/**)",
	"Read(Library/Keychains/*)":  "Read(~/Library/Keychains/**)",
	"Edit(Library/Keychains/*)":  "Edit(~/Library/Keychains/**)",
	"Read(.aws/credentials)":     "Read(~/.aws/credentials)",
	"Edit(.aws/credentials)":     "Edit(~/.aws/credentials)",
	"Read(.config/gh/hosts.yml)": "Read(~/.config/gh/hosts.yml)",
	"Edit(.config/gh/hosts.yml)": "Edit(~/.config/gh/hosts.yml)",
}

// InjectionResult reports the settings file a call handled, whether it
// changed and any warning about lost comments.
type InjectionResult struct {
	Changed  bool
	Files    []string
	Warnings []string
}

// TargetPath returns the settings file Inject writes for the adapter, or ""
// when the agent has no permission policy.
func TargetPath(homeDir string, adapter agents.Adapter) string {
	if adapter.Agent() != model.AgentClaudeCode {
		return ""
	}
	return adapter.SettingsPath(homeDir)
}

// Inject merges the permission policy into the adapter's settings file.
func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	return InjectAtPath(TargetPath(homeDir, adapter), adapter)
}

// InjectAtPath merges the permission policy into the settings file at
// settingsPath. It does nothing for an empty path or another agent.
func InjectAtPath(settingsPath string, adapter agents.Adapter) (InjectionResult, error) {
	if settingsPath == "" || adapter.Agent() != model.AgentClaudeCode {
		return InjectionResult{}, nil
	}
	base, err := readSettings(settingsPath)
	if err != nil {
		return InjectionResult{}, err
	}
	policy, err := policyFor(base)
	if err != nil {
		return InjectionResult{}, err
	}
	merged, warnings, err := mergePolicy(settingsPath, base, policy)
	if err != nil {
		return InjectionResult{}, err
	}
	written, err := filemerge.WriteFileAtomic(settingsPath, merged, filemerge.ExistingFileMode(settingsPath, settingsFileMode))
	if err != nil {
		return InjectionResult{}, err
	}
	return InjectionResult{Changed: written.Changed, Files: []string{settingsPath}, Warnings: warnings}, nil
}

// readSettings returns the file's bytes; a missing file is an empty document.
func readSettings(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read json file %q: %w", path, err)
	}
	return content, nil
}

// mergePolicy merges policy into base, keeping comments when it can. When
// the comment-preserving merge refuses, the merge for the path's extension
// runs instead and the refusal becomes a warning.
func mergePolicy(path string, base, policy []byte) ([]byte, []string, error) {
	merged, refusal := filemerge.MergeJSONCObjects(base, policy)
	if refusal == nil {
		return merged, nil, nil
	}
	merged, err := filemerge.MergeJSONObjectsForPath(path, base, policy)
	if err != nil {
		return nil, nil, err
	}
	return merged, []string{filemerge.CommentsNotPreservedWarning(path, refusal)}, nil
}

// policyFor returns the policy document to merge into base: the default
// policy when the user owns no mode and no list, otherwise the default
// adjusted around what the user owns.
func policyFor(base []byte) ([]byte, error) {
	existing, ok := existingPermissions(base)
	if !ok {
		return claudeCodeOverlayJSON, nil
	}
	_, hasDeny := existing[denyKey]
	_, hasAsk := existing[askKey]
	keepMode := ownsMode(existing)
	if !keepMode && !hasDeny && !hasAsk {
		return claudeCodeOverlayJSON, nil
	}

	policy, err := defaultPermissions()
	if err != nil {
		return nil, err
	}
	if keepMode {
		delete(policy, modeKey)
	}
	var moved []any
	if hasDeny {
		moved = adjustDeny(policy, existing[denyKey])
	}
	if hasAsk {
		adjustAsk(policy, existing[askKey], moved)
	}
	return json.Marshal(map[string]any{permissionsKey: policy})
}

// existingPermissions returns the permissions object of the settings
// document, if the document has one.
func existingPermissions(base []byte) (map[string]any, bool) {
	document, err := filemerge.UnmarshalJSONObject(base)
	if err != nil {
		return nil, false
	}
	existing, ok := document[permissionsKey].(map[string]any)
	return existing, ok
}

// ownsMode reports whether the user set a mode other than the legacy one.
func ownsMode(existing map[string]any) bool {
	mode, present := existing[modeKey]
	return present && mode != any(legacyMode)
}

func defaultPermissions() (map[string]any, error) {
	var document map[string]map[string]any
	if err := json.Unmarshal(claudeCodeOverlayJSON, &document); err != nil {
		return nil, fmt.Errorf("decode default permissions: %w", err)
	}
	return document[permissionsKey], nil
}

// adjustDeny puts the user's deny list into the policy, anchored and with
// the legacy default set taken out, and returns the rules taken out. A deny
// value that is not a list is left to the user.
func adjustDeny(policy map[string]any, existing any) (moved []any) {
	list, isList := existing.([]any)
	if !isList {
		delete(policy, denyKey)
		return nil
	}
	askRules, _ := policy[askKey].([]any)
	kept, moved := splitLegacyDefaults(anchorRules(list), askRules)
	policy[denyKey] = kept
	return moved
}

// adjustAsk puts the user's ask list into the policy, followed by the moved
// rules it lacks. An ask value that is not a list is left to the user.
func adjustAsk(policy map[string]any, existing any, moved []any) {
	list, isList := existing.([]any)
	if !isList {
		delete(policy, askKey)
		return
	}
	owned := ruleSet(list)
	ask := append([]any{}, list...)
	for _, rule := range moved {
		if !owned[rule.(string)] {
			ask = append(ask, rule)
		}
	}
	policy[askKey] = ask
}

// anchorRules rewrites each stale rule to its anchored spelling, in place,
// and drops it when that spelling is already in the list.
func anchorRules(list []any) []any {
	present := ruleSet(list)
	anchored := make([]any, 0, len(list))
	for _, entry := range list {
		rule, _ := entry.(string)
		replacement, stale := anchoredRules[rule]
		switch {
		case !stale:
			anchored = append(anchored, entry)
		case !present[replacement]:
			present[replacement] = true
			anchored = append(anchored, replacement)
		}
	}
	return anchored
}

// splitLegacyDefaults separates the default ask rules from list when list
// holds every one of them. Otherwise nothing moves.
func splitLegacyDefaults(list, askRules []any) (kept, moved []any) {
	present := ruleSet(list)
	for _, rule := range askRules {
		if !present[rule.(string)] {
			return list, nil
		}
	}
	defaults := ruleSet(askRules)
	kept = make([]any, 0, len(list))
	for _, entry := range list {
		if rule, isString := entry.(string); isString && defaults[rule] {
			moved = append(moved, entry)
			continue
		}
		kept = append(kept, entry)
	}
	return kept, moved
}

// ruleSet returns the string entries of list as a set.
func ruleSet(list []any) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, entry := range list {
		if rule, isString := entry.(string); isString {
			set[rule] = true
		}
	}
	return set
}
