package reviewtransaction

// ReviewerContextLevel records how reviewer context reached the reviewer.
type ReviewerContextLevel string

const (
	ReviewerContextLevelProviderCommand     ReviewerContextLevel = "provider_command"
	ReviewerContextLevelRuntimeInterception ReviewerContextLevel = "runtime_interception"
	ReviewerContextLevelProviderContract    ReviewerContextLevel = "provider_contract"
)

type lensMandate struct {
	title string
	focus string
}

// lensMandates holds the frozen title and focus of each long lens name.
var lensMandates = map[string]lensMandate{
	LensRisk: {
		title: "R1 Risk",
		focus: "Inspect security, authorization, data exposure or loss, unsafe input handling, secrets, and dependency vulnerabilities. Require backend enforcement and concrete exploit or scanner evidence; do not report hypothetical risk without a reachable impact.",
	},
	LensResilience: {
		title: "R4 Resilience",
		focus: "Inspect failure handling, rollback or fix-forward behavior, retry safety, graceful degradation, observability, latency, and load. Require a concrete production failure mode or measured impact; do not report generic operational speculation.",
	},
	LensReadability: {
		title: "R2 Readability",
		focus: "Inspect maintainability defects that obscure behavior: misleading names, duplicated or dead logic, unexplained business constants, unsafe complexity, and missing change context. Report style only when it hides a concrete defect or makes the change unsafe to maintain.",
	},
	LensReliability: {
		title: "R3 Reliability",
		focus: "Inspect behavior, tests, boundaries, invalid inputs, failure paths, determinism, and regressions. Require externally observable assertions at the cheapest useful test level; report missing coverage only when it leaves candidate behavior unproved.",
	},
}

// LensMandate returns the title and focus of a long lens name; ok is false
// for anything else, short names included.
func LensMandate(lens string) (string, string, bool) {
	mandate, ok := lensMandates[lens]
	if !ok {
		return "", "", false
	}
	return mandate.title, mandate.focus, true
}
