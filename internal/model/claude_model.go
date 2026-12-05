package model

import (
	"slices"
	"strings"
)

// ClaudeModelAlias is a Claude model family name as written in agent
// frontmatter.
type ClaudeModelAlias string

const (
	ClaudeModelFable  ClaudeModelAlias = "fable"
	ClaudeModelOpus   ClaudeModelAlias = "opus"
	ClaudeModelSonnet ClaudeModelAlias = "sonnet"
	ClaudeModelHaiku  ClaudeModelAlias = "haiku"
)

// ClaudeEffort is a reasoning effort level. The empty value inherits the
// session default and writes no effort.
type ClaudeEffort string

const (
	ClaudeEffortDefault ClaudeEffort = ""
	ClaudeEffortLow     ClaudeEffort = "low"
	ClaudeEffortMedium  ClaudeEffort = "medium"
	ClaudeEffortHigh    ClaudeEffort = "high"
	ClaudeEffortXHigh   ClaudeEffort = "xhigh"
	ClaudeEffortMax     ClaudeEffort = "max"
)

// The two closed sets every validity rule derives from. The effort order is
// the display order, default first.
var (
	claudeModelAliases = [...]ClaudeModelAlias{
		ClaudeModelFable, ClaudeModelOpus, ClaudeModelSonnet, ClaudeModelHaiku,
	}
	claudeEfforts = [...]ClaudeEffort{
		ClaudeEffortDefault, ClaudeEffortLow, ClaudeEffortMedium,
		ClaudeEffortHigh, ClaudeEffortXHigh, ClaudeEffortMax,
	}
)

// claudeFallbackRole is the row used for roles without one of their own.
const claudeFallbackRole = "default"

// claudeBuiltinEffort is the effort of every built-in row.
const claudeBuiltinEffort = ClaudeEffortMedium

// claudeBuiltinModels is the built-in role table. It never leaves the
// package: ClaudeDefaultAssignments hands out copies.
var claudeBuiltinModels = map[string]ClaudeModelAlias{
	"lsh-explore":      ClaudeModelHaiku,
	"lsh-work":         ClaudeModelSonnet,
	"lsh-verify":       ClaudeModelOpus,
	"lsh-judge-a":      ClaudeModelOpus,
	"lsh-judge-b":      ClaudeModelSonnet,
	"lsh-fix":          ClaudeModelSonnet,
	"risk":             ClaudeModelOpus,
	"readability":      ClaudeModelSonnet,
	"reliability":      ClaudeModelSonnet,
	"resilience":       ClaudeModelSonnet,
	"refuter":          ClaudeModelOpus,
	"validator":        ClaudeModelOpus,
	claudeFallbackRole: ClaudeModelSonnet,
}

// claudeODDRoles are the rows of the rendered table. The order is a contract.
var claudeODDRoles = [...]string{"lsh-explore", "lsh-work", "lsh-verify"}

const claudeODDTableHeader = "| ODD worker class | Model | Effort |\n|---|---|---|\n"

func (a ClaudeModelAlias) String() string { return string(a) }

// Valid reports whether a is one of the four known aliases.
func (a ClaudeModelAlias) Valid() bool {
	return slices.Contains(claudeModelAliases[:], a)
}

// Valid reports whether e is a known effort; the empty default is one.
func (e ClaudeEffort) Valid() bool {
	return slices.Contains(claudeEfforts[:], e)
}

// ClaudePhaseAssignment pins a role to a model and an effort.
type ClaudePhaseAssignment struct {
	Model  ClaudeModelAlias `json:"model"`
	Effort ClaudeEffort     `json:"effort,omitempty"`
}

// Valid reports whether the model is known and the effort is allowed for it.
func (a ClaudePhaseAssignment) Valid() bool {
	return a.Model.Valid() && a.Effort.Valid()
}

// ClaudeEffortsForModel returns the efforts offered for alias in display
// order, default first. An unknown alias gets the default only.
func ClaudeEffortsForModel(alias ClaudeModelAlias) []ClaudeEffort {
	if !alias.Valid() {
		return []ClaudeEffort{ClaudeEffortDefault}
	}
	return slices.Clone(claudeEfforts[:])
}

// ClaudeEffortAllowedForModel reports whether effort is offered for alias.
// An unknown alias still allows the default effort.
func ClaudeEffortAllowedForModel(alias ClaudeModelAlias, effort ClaudeEffort) bool {
	if !alias.Valid() {
		return effort == ClaudeEffortDefault
	}
	return effort.Valid()
}

// ResolveClaudeAssignment returns the model and effort for role. A valid
// phases entry wins, then a valid legacy alias (with the default effort, not
// the built-in one), then the built-in row. A role that no layer knows gets
// the same lookup for the fallback role.
func ResolveClaudeAssignment(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment, role string) ClaudePhaseAssignment {
	if assignment, ok := lookupClaudeAssignment(legacy, phases, role); ok {
		return assignment
	}
	assignment, _ := lookupClaudeAssignment(legacy, phases, claudeFallbackRole)
	return assignment
}

func lookupClaudeAssignment(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment, role string) (ClaudePhaseAssignment, bool) {
	if assignment, ok := phases[role]; ok && assignment.Valid() {
		return assignment, true
	}
	if alias, ok := legacy[role]; ok && alias.Valid() {
		return ClaudePhaseAssignment{Model: alias}, true
	}
	if alias, ok := claudeBuiltinModels[role]; ok {
		return ClaudePhaseAssignment{Model: alias, Effort: claudeBuiltinEffort}, true
	}
	return ClaudePhaseAssignment{}, false
}

// RenderClaudeODDAssignments renders the resolved ODD worker assignments as a
// Markdown table. An empty effort is shown as "default".
func RenderClaudeODDAssignments(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment) string {
	var b strings.Builder
	b.Grow(len(claudeODDTableHeader) + len(claudeODDRoles)*48)
	b.WriteString(claudeODDTableHeader)
	for _, role := range claudeODDRoles {
		assignment := ResolveClaudeAssignment(legacy, phases, role)
		effort := string(assignment.Effort)
		if effort == "" {
			effort = "default"
		}
		b.WriteString("| `")
		b.WriteString(role)
		b.WriteString("` | `")
		b.WriteString(string(assignment.Model))
		b.WriteString("` | `")
		b.WriteString(effort)
		b.WriteString("` |\n")
	}
	return b.String()
}

// ClaudePhaseAssignmentsFromLegacy converts model-only assignments to
// model-plus-effort ones with the default effort, dropping unknown aliases.
// A nil map stays nil.
func ClaudePhaseAssignmentsFromLegacy(assignments map[string]ClaudeModelAlias) map[string]ClaudePhaseAssignment {
	if assignments == nil {
		return nil
	}
	phases := make(map[string]ClaudePhaseAssignment, len(assignments))
	for role, alias := range assignments {
		if alias.Valid() {
			phases[role] = ClaudePhaseAssignment{Model: alias}
		}
	}
	return phases
}

// ClaudeDefaultAssignments returns a new copy of the built-in role table.
func ClaudeDefaultAssignments() map[string]ClaudePhaseAssignment {
	defaults := make(map[string]ClaudePhaseAssignment, len(claudeBuiltinModels))
	for role, alias := range claudeBuiltinModels {
		defaults[role] = ClaudePhaseAssignment{Model: alias, Effort: claudeBuiltinEffort}
	}
	return defaults
}
