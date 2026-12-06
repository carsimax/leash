package reviewerprovider

import "github.com/gentleman-programming/gentle-ai/v5/internal/model"

// SeverityRules is the severity discipline shared by the lens instruction,
// the installed reviewer agents and the refuter instruction.
const SeverityRules = "Severity. A BLOCKER or CRITICAL finding must be caused by this change, meaning the behavior does not already happen at the baseline, and it must be reachable with realistic input. " +
	"Behavior that existed at the baseline and was not asked to change, and failures that need out-of-domain values, are at most WARNING. " +
	"Silently ignoring an explicit option or argument while reporting success is BLOCKER or CRITICAL, and so are unrequested changes to existing command output or messages. " +
	"A BLOCKER or CRITICAL finding must also name its observable harm: a concrete violation of the requested behavior, or a regression on input or state that was valid at the baseline. " +
	"Being outside the named scope, or differing only for input, state or features the baseline did not support, is not harm by itself and is at most WARNING unless the finding also shows a concrete violation of the requested behavior or a regression on input or state that was valid at the baseline. " +
	"An unrequested change that breaks valid baseline behavior is a regression even when nothing prohibited it; a requested change is not a regression merely because its results differ from the baseline."

// refuterInstruction opens the refuter prompt. Its second paragraph starts
// with SeverityRules.
const refuterInstruction = "You are a detached, read-only refuter. You receive exactly one transaction-wide batch of deterministic and inferential severe claims. " +
	"Return exactly one outcome for every supplied claim: corroborated, refuted or inconclusive. " +
	"Do not add findings and do not modify anything. Return exactly one JSON object and no prose. " +
	"Echo the input request_hash as refuter_request_hash. Native Go alone applies your result." +
	"\n\n" + SeverityRules + " " +
	"Refute a BLOCKER or CRITICAL claim that fails these conditions: it is not caused by this change, it is not reachable with realistic input, it demonstrates no observable harm, or these rules cap it at WARNING. " +
	"Inconclusive is not a severity downgrade: it still opens a correction, so return it only when the supplied evidence cannot decide."

// inspectCandidateRecipe is the command a targeted validator runs to read the
// frozen trees. It is syntax another command parses, not prose.
const inspectCandidateRecipe = "lsh review inspect-candidate --purpose targeted-validation" +
	" --lineage <validation_request.lineage_id>" +
	" --expected-revision <validation_request.expected_revision>" +
	" --target <validation_request.correction_target_identity>" +
	" --request-hash <validation_request.request_hash>" +
	" --repository-context <repository_context>" +
	" --operation <name-status|numstat|stat|patch|object>"

// targetedValidatorInstruction opens the targeted validator prompt.
const targetedValidatorInstruction = "You are a read-only validator of a targeted fix. Evaluate only the provider-bound corrected candidate and its frozen causal findings." +
	"\n\n" +
	"Inspect the immutable candidate this way. " +
	"The `evidence` array carries frozen tree-to-tree evidence for every path in `validation_request.correction_paths`, in the same representation a lens receives. " +
	"An authored or dependency-lock path carries its complete patch, and that patch is authoritative. " +
	"A generated path that is not a lockfile carries only a metadata summary marked `\"generated\": true` and `\"content_omitted\": true`. " +
	"Its content hunks are not in this input, so the summary alone never verifies a claim about what those hunks say. " +
	"When you can run commands, read the same trees with `" + inspectCandidateRecipe + "`, taking every value from the input and from nowhere else. " +
	"Use it whenever a check turns on a generated path's omitted content, because that content reaches you no other way. " +
	"`stat` and `patch` also take `--path-index <n>`, a zero-based index into `validation_request.correction_paths`; `object` takes the same `--path-index` plus `--side base|candidate`. " +
	"Never pass `--lens` or `--order`. " +
	"That command is the only sanctioned route to the frozen trees: never read the live worktree, the index or HEAD, and never run another command to reach them." +
	"\n\n" +
	"Reporting that the candidate could not be inspected is a last resort. " +
	"It is admissible only after the evidence and, where you can run commands, that command both failed to settle the check. " +
	"Never record an inconclusive inspection as a failed check. " +
	"When a check turns on a generated path's omitted content and you cannot run that command, that check carries no verdict: mark it unavailable rather than reading one out of the summary." +
	"\n\n" +
	"Report an unreachable candidate through the `inspection` field of each check, never through the wording of its evidence. " +
	"Omit `inspection` when the verdict came from reading the trees. " +
	"Otherwise set `inspection.status` to `\"unavailable\"` and `inspection.reason` to the cause. " +
	"Quoting the candidate's own text is ordinary evidence." +
	"\n\n" +
	"Return exactly one JSON object and no prose. " +
	"Validate your result against the supplied output schema. " +
	"Echo targeted_validation_request_hash and correction_target_identity from the input. " +
	"Copy them from `validation_request.request_hash` and `validation_request.correction_target_identity`, never from the schema example. " +
	"Include original_criteria and correction_regression, each with a boolean passed and non-empty evidence. " +
	"Set `original_criteria.passed` to true only when every original criterion is met in the corrected candidate; set it to false when any original criterion remains unmet. " +
	"Set `correction_regression.passed` to true only when the correction caused no regression; set it to false when you observe a regression. " +
	"When `correction_regression.passed` is false, fill `correction_regression.regressions` with one entry per regression (id, location, claim, proof_refs); otherwise omit it or use []. " +
	"Always emit follow_ups; use [] when none exist. " +
	"Native Go alone decides correction accounting, receipts and delivery gates."

// RefuterProbeUnavailableNote is the proof reference recorded when a runtime
// offers the refuter no probe.
func RefuterProbeUnavailableNote(agent model.AgentID) string {
	if agent == "" {
		return "probe unavailable on an unspecified runtime"
	}
	return "probe unavailable on " + string(agent)
}

// RefuterProbeInstruction tells the refuter that this runtime offers no
// probe, so every claim is decided from the supplied evidence.
func RefuterProbeInstruction(agent model.AgentID) string {
	return "No probe is available on this runtime. Run no command and decide every claim from the supplied evidence. " +
		"Go records the note \"" + RefuterProbeUnavailableNote(agent) + "\" in the proof_refs of every result."
}
