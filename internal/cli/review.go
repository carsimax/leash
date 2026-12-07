package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ReviewValidateSchema identifies the published gate-result document.
const ReviewValidateSchema = "lsh.review-gate-result/v1"

// reviewDeliveryPolicyAction is the action a gate result names when delivery
// is governed by repository policy rather than by this tool.
const reviewDeliveryPolicyAction = "repository-policy"

// reviewManifestArrayKey is the indented key whose array encodeReviewJSON
// renders one entry per line.
const reviewManifestArrayKey = `"changed_path_manifest": [`

// ReviewValidateResult is the gate-result document review verbs print.
type ReviewValidateResult struct {
	Schema   string                              `json:"schema"`
	Result   reviewtransaction.GateResult        `json:"result"`
	Allowed  bool                                `json:"allowed"`
	Action   string                              `json:"action"`
	Reason   string                              `json:"reason"`
	Context  reviewtransaction.GateContext       `json:"context"`
	Delivery reviewtransaction.RDDDelivery       `json:"delivery,omitempty"`
	Relation reviewtransaction.CandidateRelation `json:"relation,omitempty"`
	Next     *reviewtransaction.GateNextStep     `json:"next,omitempty"`
}

// ReviewGateDeniedError reports a lifecycle gate that did not allow the
// requested operation.
type ReviewGateDeniedError struct {
	Result  reviewtransaction.GateResult
	Reason  string
	Context reviewtransaction.GateContext
	Cause   error
}

const (
	reviewEscalatedSuccessorPlaceholder = "<new-lineage-name>"
	reviewDiscoveryDenialContinuation   = "no terminal review receipt governs this candidate; review it with lsh review start"
)

func (err ReviewGateDeniedError) Error() string {
	message := "review lifecycle gate denied: " + string(err.Result)
	reason := strings.TrimSpace(err.Reason)

	if err.Result == reviewtransaction.GateEscalated {
		return message + ": " + reviewEscalatedContinuation(reason, err.Context)
	}
	if scope := err.Context.ScopeChange; err.Result == reviewtransaction.GateScopeChanged && scope != nil && strings.TrimSpace(scope.RecoveryOperation) != "" {
		return r8ScopeChangedMessage(message, scope)
	}
	if denial := err.Context.Denial; denial != nil && denial.Stage == "receipt-discovery" &&
		(denial.Code == string(ReviewReceiptMissing) || denial.Code == string(ReviewReceiptUnrelated)) {
		return message + ": " + reviewDiscoveryDenialContinuation
	}
	if err.Result == reviewtransaction.GateAllow {
		return message
	}
	if mismatch := err.Context.BaseMismatch; mismatch != nil && reason != "" {
		return message + ": " + reason + ": the reviewed base is " + mismatch.Expected + ", but this target was derived from " + mismatch.Actual
	}
	if reason != "" {
		return message + ": " + reason
	}
	return message + ": requires explicit maintainer action"
}

func (err ReviewGateDeniedError) Unwrap() error { return err.Cause }

// reviewEscalatedContinuation names the successor recovery for a terminally
// escalated lineage, binding the exact predecessor when the context has it.
func reviewEscalatedContinuation(reason string, gate reviewtransaction.GateContext) string {
	statement := reason
	if statement == "" {
		statement = "this authority is terminally escalated"
	}
	lineage := strings.TrimSpace(gate.LineageID)
	revision := strings.TrimSpace(gate.StoreRevision)
	if lineage != "" && revision != "" {
		return fmt.Sprintf("%s; this lineage is terminal, so change the candidate and review the fix as a successor: lsh review recover --predecessor-lineage %s --expected-predecessor-revision %s --successor-lineage %s --disposition escalated",
			statement, lineage, revision, reviewEscalatedSuccessorPlaceholder)
	}
	return statement + "; this lineage is terminal, so change the candidate and review the fix as a successor, reading the predecessor lineage and revision from lsh review status: lsh review recover --predecessor-lineage <lineage-id> --expected-predecessor-revision <store-revision> --successor-lineage " + reviewEscalatedSuccessorPlaceholder + " --disposition escalated"
}

func r8ScopeChangedMessage(message string, scope *reviewtransaction.GateScopeChangeDiagnostics) string {
	operation := reviewRunnableCommand(scope.RecoveryOperation)
	if scope.DifferingPathCount > 0 {
		noun := "paths"
		if scope.DifferingPathCount == 1 {
			noun = "path"
		}
		message += fmt.Sprintf(": %d %s in this candidate that no terminal receipt covers", scope.DifferingPathCount, noun)
	}
	if scope.RecoveryScope == reviewtransaction.RecoveryScopeCommittedBaseDiff && scope.RecoveryBaseRef != "" {
		operation += " --base-ref " + scope.RecoveryBaseRef + " --committed-only"
	}
	demanded := reviewRecoveryDemandedInputs(scope)
	if len(demanded) == 0 {
		return message + ": recover via " + operation
	}
	return message + ": recover via " + operation + " (requires: " + strings.Join(demanded, ", ") + ")"
}

// reviewRecoveryDemandedInputs lists the required recovery inputs the
// recovery command does not derive itself, in their original order.
func reviewRecoveryDemandedInputs(scope *reviewtransaction.GateScopeChangeDiagnostics) []string {
	derived := make(map[string]bool, len(scope.RecoveryDerivedInputs))
	for _, input := range scope.RecoveryDerivedInputs {
		derived[input] = true
	}
	demanded := make([]string, 0, len(scope.RecoveryRequiredInputs))
	for _, input := range scope.RecoveryRequiredInputs {
		if !derived[input] {
			demanded = append(demanded, input)
		}
	}
	return demanded
}

// reviewRunnableCommand turns a dotted review operation identifier into the
// command a human runs; anything else is returned trimmed.
func reviewRunnableCommand(operation string) string {
	trimmed := strings.TrimSpace(operation)
	rest, ok := strings.CutPrefix(trimmed, "review.")
	if !ok {
		return trimmed
	}
	return "lsh review " + strings.ReplaceAll(rest, "_", "-")
}

// reviewGateAction names what a caller does next for a gate result.
func reviewGateAction(result reviewtransaction.GateResult) string {
	switch result {
	case reviewtransaction.GateAllow:
		return "continue"
	case reviewtransaction.GateEscalated:
		return "review.status"
	default:
		return "explicit-maintainer-action"
	}
}

// newReviewFlagSet builds the flag set of one review verb with the shared
// usage layout.
func newReviewFlagSet(name string, stdout io.Writer, details string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stdout)
	flags.Usage = func() {
		_, _ = io.WriteString(flags.Output(), r8ReviewUsage(flags, details))
	}
	return flags
}

func r8ReviewUsage(flags *flag.FlagSet, details string) string {
	var usage strings.Builder
	fmt.Fprintf(&usage, "Usage: lsh %s [flags]\n\n%s\n\nFlags:\n", flags.Name(), details)
	flags.VisitAll(func(entry *flag.Flag) {
		usage.WriteString("  --" + entry.Name)
		if !r8IsBoolFlag(entry) {
			usage.WriteString(" <value>")
		}
		usage.WriteString("\n      " + entry.Usage)
		if entry.DefValue != "" {
			fmt.Fprintf(&usage, " (default %q)", entry.DefValue)
		}
		usage.WriteString("\n")
	})
	usage.WriteString("  -h, --help\n      show this help\n")
	return usage.String()
}

func r8IsBoolFlag(entry *flag.Flag) bool {
	boolean, ok := entry.Value.(interface{ IsBoolFlag() bool })
	return ok && boolean.IsBoolFlag()
}

// parseReviewFlags parses args into flags. A help request yields nil (the
// usage is already printed); a parse error or a boolean flag given a
// separate value yields a typed preflight refusal.
func parseReviewFlags(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return reviewPreflightError(err)
	}
	if hint := reviewBooleanFlagSpacedValueHint(flags, args); hint != "" {
		return reviewPreflightError(errors.New(hint))
	}
	return nil
}

// reviewBooleanFlagSpacedValueHint explains `--flag true`, where the flag
// package stopped at the detached value of a boolean flag.
func reviewBooleanFlagSpacedValueHint(flags *flag.FlagSet, args []string) string {
	leftover := flags.Args()
	if len(leftover) == 0 || (leftover[0] != "true" && leftover[0] != "false") {
		return ""
	}
	index := len(args) - len(leftover)
	if index < 1 || index > len(args) {
		return ""
	}
	previous := args[index-1]
	if previous == "--" || !strings.HasPrefix(previous, "-") || strings.Contains(previous, "=") {
		return ""
	}
	name := strings.TrimPrefix(strings.TrimPrefix(previous, "-"), "-")
	entry := flags.Lookup(name)
	if entry == nil || !r8IsBoolFlag(entry) {
		return ""
	}
	value := leftover[0]
	return fmt.Sprintf("boolean flag --%s takes --%s or --%s=%s, not a separate value; got %q", name, name, name, value, value)
}

// reviewHelpRequested reports whether any argument is exactly -h or --help.
func reviewHelpRequested(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

// encodeReviewJSON prints value as two-space indented JSON with every
// changed-path manifest rendered one entry per line, then a newline.
func encodeReviewJSON(stdout io.Writer, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, payload, "", "  "); err != nil {
		return err
	}
	output := compactReviewChangedPathManifests(indented.Bytes())
	output = append(output, '\n')
	_, err = stdout.Write(output)
	return err
}

// compactReviewChangedPathManifests rewrites every changed_path_manifest
// array that is a real object key so each entry occupies one compact line.
func compactReviewChangedPathManifests(indented []byte) []byte {
	output := make([]byte, 0, len(indented))
	position := 0
	for {
		key := indexReviewManifestArrayKey(indented, position)
		if key < 0 {
			break
		}
		open := key + len(reviewManifestArrayKey) - 1
		end := reviewJSONArrayEnd(indented, open)
		if end < 0 {
			output = append(output, indented[position:open+1]...)
			position = open + 1
			continue
		}
		entries, ok := compactReviewManifestEntries(indented[open : end+1])
		if !ok {
			output = append(output, indented[position:end+1]...)
			position = end + 1
			continue
		}
		output = append(output, indented[position:open]...)
		output = append(output, r8ManifestArray(entries, reviewJSONLineIndent(indented, key))...)
		position = end + 1
	}
	return append(output, indented[position:]...)
}

func r8ManifestArray(entries [][]byte, indent []byte) []byte {
	if len(entries) == 0 {
		return []byte("[]")
	}
	array := []byte("[\n")
	for index, entry := range entries {
		if index > 0 {
			array = append(array, ",\n"...)
		}
		array = append(array, indent...)
		array = append(array, "  "...)
		array = append(array, entry...)
	}
	array = append(array, '\n')
	array = append(array, indent...)
	return append(array, ']')
}

// compactReviewManifestEntries decodes one array and compacts each element.
func compactReviewManifestEntries(array []byte) ([][]byte, bool) {
	var elements []json.RawMessage
	if err := json.Unmarshal(array, &elements); err != nil {
		return nil, false
	}
	entries := make([][]byte, 0, len(elements))
	for _, element := range elements {
		var compact bytes.Buffer
		if err := json.Compact(&compact, element); err != nil {
			return nil, false
		}
		entries = append(entries, compact.Bytes())
	}
	return entries, true
}

// indexReviewManifestArrayKey finds the next manifest key at or after from
// that starts its line.
func indexReviewManifestArrayKey(indented []byte, from int) int {
	for from < len(indented) {
		found := bytes.Index(indented[from:], []byte(reviewManifestArrayKey))
		if found < 0 {
			return -1
		}
		index := from + found
		if reviewJSONLineStart(indented, index) {
			return index
		}
		from = index + 1
	}
	return -1
}

// reviewJSONLineStart reports whether only spaces separate index from the
// start of its line.
func reviewJSONLineStart(indented []byte, index int) bool {
	for cursor := index - 1; cursor >= 0; cursor-- {
		switch indented[cursor] {
		case ' ':
			continue
		case '\n':
			return true
		default:
			return false
		}
	}
	return true
}

// reviewJSONLineIndent returns the run of spaces before index on its line.
func reviewJSONLineIndent(indented []byte, index int) []byte {
	start := index
	for start > 0 && indented[start-1] == ' ' {
		start--
	}
	return indented[start:index]
}

// reviewJSONArrayEnd returns the index of the ] that closes the array opening
// at open, or -1 when there is none.
func reviewJSONArrayEnd(indented []byte, open int) int {
	if open < 0 || open >= len(indented) || indented[open] != '[' {
		return -1
	}
	depth := 0
	inString, escaped := false, false
	for index := open; index < len(indented); index++ {
		char := indented[index]
		if inString {
			switch {
			case escaped:
				escaped = false
			case char == '\\':
				escaped = true
			case char == '"':
				inString = false
			}
			continue
		}
		switch char {
		case '"':
			inString = true
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				if char == ']' {
					return index
				}
				return -1
			}
		}
	}
	return -1
}
