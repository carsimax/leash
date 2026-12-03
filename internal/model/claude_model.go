package model

import (
	"fmt"
	"maps"
	"strings"
)

// ClaudeModelAlias represents one of the Claude model tiers used for
// per-phase model assignments in the SDD orchestrator.
//
// Only four values are valid: ClaudeModelFable, ClaudeModelOpus,
// ClaudeModelSonnet, ClaudeModelHaiku.
type ClaudeModelAlias string

const (
	// ClaudeModelFable is the highest-reasoning tier, above opus, for the most
	// demanding architectural and review work. Maps to the current
	// claude-fable-* family.
	ClaudeModelFable ClaudeModelAlias = "fable"

	// ClaudeModelOpus is the high-capability tier, best for architectural decisions
	// and orchestration. Maps to the current claude-opus-* family.
	ClaudeModelOpus ClaudeModelAlias = "opus"

	// ClaudeModelSonnet is the balanced tier, suitable for most SDD phases.
	// Maps to the current claude-sonnet-* family.
	ClaudeModelSonnet ClaudeModelAlias = "sonnet"

	// ClaudeModelHaiku is the lightweight tier, ideal for mechanical tasks like
	// archiving or simple copy work. Maps to the current claude-haiku-* family.
	ClaudeModelHaiku ClaudeModelAlias = "haiku"
)

// String returns the string representation of the alias.
func (a ClaudeModelAlias) String() string {
	return string(a)
}

// Valid reports whether the alias is one of the known Claude model tiers.
func (a ClaudeModelAlias) Valid() bool {
	switch a {
	case ClaudeModelFable, ClaudeModelOpus, ClaudeModelSonnet, ClaudeModelHaiku:
		return true
	default:
		return false
	}
}

// ClaudeEffort represents a Claude Code subagent effort frontmatter value.
// The empty value means inherit the session/model default and should not be
// written as frontmatter.
type ClaudeEffort string

const (
	ClaudeEffortDefault ClaudeEffort = ""
	ClaudeEffortLow     ClaudeEffort = "low"
	ClaudeEffortMedium  ClaudeEffort = "medium"
	ClaudeEffortHigh    ClaudeEffort = "high"
	ClaudeEffortXHigh   ClaudeEffort = "xhigh"
	ClaudeEffortMax     ClaudeEffort = "max"
)

// Valid reports whether the effort is one of Claude Code's known effort values.
func (e ClaudeEffort) Valid() bool {
	switch e {
	case ClaudeEffortDefault, ClaudeEffortLow, ClaudeEffortMedium, ClaudeEffortHigh, ClaudeEffortXHigh, ClaudeEffortMax:
		return true
	default:
		return false
	}
}

// ClaudeEffortsForModel returns the official Claude Code effort choices for a
// model alias. The first entry is always the default/empty value.
func ClaudeEffortsForModel(alias ClaudeModelAlias) []ClaudeEffort {
	switch alias {
	case ClaudeModelFable, ClaudeModelOpus, ClaudeModelSonnet, ClaudeModelHaiku:
		return []ClaudeEffort{ClaudeEffortDefault, ClaudeEffortLow, ClaudeEffortMedium, ClaudeEffortHigh, ClaudeEffortXHigh, ClaudeEffortMax}
	default:
		return []ClaudeEffort{ClaudeEffortDefault}
	}
}

// ClaudeEffortAllowedForModel reports whether effort is valid for alias.
func ClaudeEffortAllowedForModel(alias ClaudeModelAlias, effort ClaudeEffort) bool {
	if !effort.Valid() {
		return false
	}
	for _, allowed := range ClaudeEffortsForModel(alias) {
		if effort == allowed {
			return true
		}
	}
	return false
}

// ClaudePhaseAssignment configures the Claude Code model and effort for one
// SDD/JD phase subagent. Empty Effort means inherit the session/model default.
type ClaudePhaseAssignment struct {
	Model  ClaudeModelAlias `json:"model"`
	Effort ClaudeEffort     `json:"effort,omitempty"`
}

// Valid reports whether the model is valid and the effort is supported by it.
func (a ClaudePhaseAssignment) Valid() bool {
	return a.Model.Valid() && ClaudeEffortAllowedForModel(a.Model, a.Effort)
}

// ResolveClaudeAssignment uses valid phase assignments over legacy choices and
// the built-in role defaults. The internal "default" row is a safety fallback
// for a role missing from that table; the picker does not expose it.
func ResolveClaudeAssignment(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment, role string) ClaudePhaseAssignment {
	merged := ClaudeDefaultAssignments()
	maps.Copy(merged, ClaudePhaseAssignmentsFromLegacy(legacy))
	for key, value := range phases {
		if value.Valid() {
			merged[key] = value
		}
	}
	if value, ok := merged[role]; ok {
		return value
	}
	return merged["default"]
}

// RenderClaudeODDAssignments renders the informational table of the model and
// effort each ODD worker agent pins in its frontmatter.
func RenderClaudeODDAssignments(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment) string {
	var b strings.Builder
	b.WriteString("| ODD worker class | Model | Effort |\n|---|---|---|\n")
	for _, role := range []string{"lsh-explore", "lsh-work", "lsh-verify"} {
		assignment := ResolveClaudeAssignment(legacy, phases, role)
		effort := string(assignment.Effort)
		if assignment.Effort == ClaudeEffortDefault {
			effort = "default"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | `%s` |\n", role, assignment.Model, effort)
	}
	return b.String()
}

// ClaudePhaseAssignmentsFromLegacy converts the historical model-only map into
// model+effort assignments with default effort. Invalid aliases are ignored.
func ClaudePhaseAssignmentsFromLegacy(assignments map[string]ClaudeModelAlias) map[string]ClaudePhaseAssignment {
	if assignments == nil {
		return nil
	}
	converted := make(map[string]ClaudePhaseAssignment, len(assignments))
	for key, alias := range assignments {
		if !alias.Valid() {
			continue
		}
		converted[key] = ClaudePhaseAssignment{Model: alias, Effort: ClaudeEffortDefault}
	}
	return converted
}

// ClaudeDefaultAssignments returns a fresh copy of the built-in model and
// effort for every configurable Claude role. The per-role picker starts from
// it, and ResolveClaudeAssignment falls back to it.
func ClaudeDefaultAssignments() map[string]ClaudePhaseAssignment {
	opus := ClaudePhaseAssignment{Model: ClaudeModelOpus, Effort: ClaudeEffortMedium}
	sonnet := ClaudePhaseAssignment{Model: ClaudeModelSonnet, Effort: ClaudeEffortMedium}
	haiku := ClaudePhaseAssignment{Model: ClaudeModelHaiku, Effort: ClaudeEffortMedium}
	return map[string]ClaudePhaseAssignment{
		"lsh-explore": haiku,
		"lsh-work":    sonnet,
		"lsh-verify":  opus,
		"lsh-judge-a": opus,
		"lsh-judge-b": sonnet,
		"lsh-fix":     sonnet,
		"risk":        opus,
		"readability": sonnet,
		"reliability": sonnet,
		"resilience":  sonnet,
		"refuter":     opus,
		"validator":   opus,
		"default":     sonnet,
	}
}
