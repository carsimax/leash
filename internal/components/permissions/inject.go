package permissions

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

type InjectionResult struct {
	Changed bool
	Files   []string
	// Warnings lists non-fatal conditions the caller should surface once, such
	// as a settings file whose comments could not be preserved.
	Warnings []string
}

// settingsMerge merges overlay into base for path. It sets *fallback to the
// refusal of the comment-preserving merge when it had to use the strict one.
type settingsMerge func(path string, base, overlay []byte, fallback *error) ([]byte, error)

// mergeSettingsPreservingComments prefers the comment-preserving JSONC merge for
// every path and falls back to the strict path merge when it refuses, recording
// the refusal in *fallback.
func mergeSettingsPreservingComments(path string, base, overlay []byte, fallback *error) ([]byte, error) {
	merged, err := filemerge.MergeJSONCObjects(base, overlay)
	if err == nil {
		return merged, nil
	}
	*fallback = err
	return filemerge.MergeJSONObjectsForPath(path, base, overlay)
}

// TargetPath returns the file path that permission injection creates or updates
// for the adapter, or an empty string when the agent has no supported
// permission injection target.
func TargetPath(homeDir string, adapter agents.Adapter) string {
	if agentOverlay(adapter.Agent()) == nil {
		return ""
	}
	return adapter.SettingsPath(homeDir)
}

// claudeCodeOverlayJSON sets Claude Code to auto mode, where a classifier model
// reviews actions before they run. Auto mode only works in user or managed
// settings (Claude Code ignores it in project settings); the permissions
// component only ever writes the user settings file, never a project one.
// Valid modes: "default" (alias "manual"), "acceptEdits", "plan", "auto",
// "dontAsk", "bypassPermissions".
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

// agentOverlay returns the correct permission overlay for the given agent,
// or nil if the agent does not support permission injection via settings.json.
func agentOverlay(id model.AgentID) []byte {
	switch id {
	case model.AgentClaudeCode:
		return claudeCodeOverlayJSON
	default:
		return nil
	}
}

func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	return InjectAtPath(TargetPath(homeDir, adapter), adapter)
}

// InjectAtPath writes the permission overlay to the caller-selected settings
// path while preserving each adapter's permission capability check.
func InjectAtPath(settingsPath string, adapter agents.Adapter) (InjectionResult, error) {
	if settingsPath == "" {
		return InjectionResult{}, nil
	}

	overlay := agentOverlay(adapter.Agent())
	if overlay == nil {
		return InjectionResult{}, nil
	}
	merge := settingsMerge(mergeSettingsPreservingComments)
	if adapter.Agent() == model.AgentClaudeCode {
		merge = mergeClaudeCodePermissionsForPath
	}
	var fallback error
	writeResult, err := mergeJSONFile(settingsPath, overlay, merge, &fallback)
	if err != nil {
		return InjectionResult{}, err
	}

	result := InjectionResult{Changed: writeResult.Changed, Files: []string{settingsPath}}
	if fallback != nil {
		result.Warnings = []string{filemerge.CommentsNotPreservedWarning(settingsPath, fallback)}
	}
	return result, nil
}

// legacyClaudeCodeDefaultMode is the defaultMode earlier releases installed; it
// is the only existing value a sync may replace.
const legacyClaudeCodeDefaultMode = "bypassPermissions"

// staleClaudeCodeDenyRules maps the cwd-relative home rules earlier releases
// wrote to their home-anchored replacements (#5280).
var staleClaudeCodeDenyRules = map[string]string{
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

// mergeClaudeCodePermissionsForPath seeds deny and ask only when absent. Existing
// lists, including an explicit empty list, belong to the user; reinjection must
// neither replace them nor append defaults that undo a deliberately narrowed
// policy. It anchors stale package rules in place, dropping any duplicate.
//
// Earlier releases denied the sensitive Read/Edit rules outright. When deny
// holds that whole legacy default set, those rules are moved to ask (a human
// confirms) and every other deny entry stays where it is; any other deny list is
// left as the user wrote it.
//
// defaultMode follows the same rule: leash replaces only a missing key or the
// "bypassPermissions" value earlier releases installed; any other mode the user
// chose by hand is kept.
func mergeClaudeCodePermissionsForPath(path string, base, overlay []byte, fallback *error) ([]byte, error) {
	existing, err := filemerge.UnmarshalJSONObject(base)
	if err != nil {
		return mergeSettingsPreservingComments(path, base, overlay, fallback)
	}
	permissions, _ := existing["permissions"].(map[string]any)
	mode, hasMode := permissions["defaultMode"]
	keepMode := hasMode && mode != legacyClaudeCodeDefaultMode
	_, hasDeny := permissions["deny"]
	_, hasAsk := permissions["ask"]
	if !hasDeny && !hasAsk && !keepMode {
		return mergeSettingsPreservingComments(path, base, overlay, fallback)
	}
	defaults, err := filemerge.UnmarshalJSONObject(overlay)
	if err != nil {
		return nil, err
	}
	if defaultPermissions, ok := defaults["permissions"].(map[string]any); ok {
		if keepMode {
			delete(defaultPermissions, "defaultMode")
		}
		defaultAsk, _ := defaultPermissions["ask"].([]any)
		deny, denyIsList := permissions["deny"].([]any)
		ask, askIsList := permissions["ask"].([]any)
		if hasDeny {
			delete(defaultPermissions, "deny")
		}
		if hasAsk {
			delete(defaultPermissions, "ask")
		}
		var moved []any
		if denyIsList {
			var kept []any
			kept, moved = moveDefaultAskRulesOutOfDeny(anchorStaleClaudeCodeDenyRules(deny), defaultAsk)
			defaultPermissions["deny"] = kept
		}
		if askIsList {
			defaultPermissions["ask"] = appendMissingRules(ask, moved)
		}
	}
	overlay, err = json.Marshal(defaults)
	if err != nil {
		return nil, err
	}
	return mergeSettingsPreservingComments(path, base, overlay, fallback)
}

// moveDefaultAskRulesOutOfDeny is the one-time migration of the legacy leash
// default, which denied every default ask rule. It splits deny into the entries
// to keep and the entries that exactly equal one of the default ask rules, but
// only when deny holds ALL of them. A deny list missing any default rule was
// written or narrowed by the user, so it is returned untouched; this keeps a
// rule the user deliberately put back in deny from being moved on every sync.
func moveDefaultAskRulesOutOfDeny(deny, defaultAsk []any) (kept, moved []any) {
	isDefault := map[string]bool{}
	for _, rule := range defaultAsk {
		if name, ok := rule.(string); ok {
			isDefault[name] = true
		}
	}
	inDeny := map[string]bool{}
	for _, rule := range deny {
		if name, ok := rule.(string); ok {
			inDeny[name] = true
		}
	}
	for name := range isDefault {
		if !inDeny[name] {
			return deny, nil
		}
	}
	kept = make([]any, 0, len(deny))
	for _, rule := range deny {
		if name, ok := rule.(string); ok && isDefault[name] {
			moved = append(moved, rule)
			continue
		}
		kept = append(kept, rule)
	}
	return kept, moved
}

// appendMissingRules returns list followed by each extra rule it does not
// already hold, keeping list's own entries and order.
func appendMissingRules(list, extra []any) []any {
	present := map[string]bool{}
	for _, rule := range list {
		if name, ok := rule.(string); ok {
			present[name] = true
		}
	}
	out := append(make([]any, 0, len(list)+len(extra)), list...)
	for _, rule := range extra {
		if name, ok := rule.(string); ok && present[name] {
			continue
		}
		out = append(out, rule)
	}
	return out
}

func anchorStaleClaudeCodeDenyRules(deny []any) []any {
	present := map[string]bool{}
	for _, rule := range deny {
		if name, ok := rule.(string); ok {
			present[name] = true
		}
	}
	anchored := make([]any, 0, len(deny))
	for _, rule := range deny {
		name, _ := rule.(string)
		if replacement, stale := staleClaudeCodeDenyRules[name]; stale {
			if present[replacement] {
				continue
			}
			present[replacement] = true
			rule = replacement
		}
		anchored = append(anchored, rule)
	}
	return anchored
}

func mergeJSONFile(path string, overlay []byte, merge settingsMerge, fallback *error) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	merged, err := merge(path, baseJSON, overlay, fallback)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
}

var osReadFile = func(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read json file %q: %w", path, err)
	}

	return content, nil
}
