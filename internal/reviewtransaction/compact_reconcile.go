package reviewtransaction

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// Historical anomaly classes a single invalid recovery edge can carry.
const (
	compactRecoveryEdgeUnchangedTarget        = "unchanged_target"
	compactRecoveryEdgeMalformedAuthorization = "malformed_recovery_authorization"
	compactCombinedRecoveryAnomalies          = compactRecoveryEdgeUnchangedTarget + "," + compactRecoveryEdgeMalformedAuthorization
)

// CompactInvalidRecoveryEdgeProof is a retained proof shape. Nothing writes
// it any more; it exists so historical reclaim records keep decoding.
type CompactInvalidRecoveryEdgeProof struct {
	PredecessorLineageID string `json:"predecessor_lineage_id"`
	PredecessorRevision  string `json:"predecessor_revision"`
	SuccessorRevision    string `json:"successor_revision"`
	ValidationError      string `json:"validation_error"`
}

// CompactMalformedRecoveryAuthorizationProof is a retained proof shape.
// Nothing writes it any more; it exists so historical reclaim records keep
// decoding.
type CompactMalformedRecoveryAuthorizationProof struct {
	PredecessorLineageID        string `json:"predecessor_lineage_id"`
	PredecessorRevision         string `json:"predecessor_revision"`
	SuccessorRevision           string `json:"successor_revision"`
	RecordedAuthorizationSHA256 string `json:"recorded_authorization_sha256"`
	ValidationError             string `json:"validation_error"`
}

// compactRecoveryEdgeClassification is the outcome of classifying one
// recovery edge. ValidationError is the edge's own validation failure in
// every invalid case; NonReconcilableError explains why the edge falls
// outside the reconcilable classes; DispositionClass names the class a
// disposition plan may quarantine.
type compactRecoveryEdgeClassification struct {
	Valid                       bool
	Anomalies                   []string
	ValidationError             error
	RecordedAuthorizationSHA256 string
	NonReconcilableError        error
	DispositionClass            string
}

// classifyCompactRecoveryEdgeAnomalies classifies the edge from predecessor
// to successor. It is pure and never stores the authorization text.
func classifyCompactRecoveryEdgeAnomalies(predecessor, successor CompactRecord) compactRecoveryEdgeClassification {
	edgeErr := validateCompactRecoveryEdge(predecessor, successor.State)
	if edgeErr == nil {
		return compactRecoveryEdgeClassification{Valid: true}
	}
	result := compactRecoveryEdgeClassification{ValidationError: edgeErr}
	recovery := successor.State.Recovery
	switch {
	case recovery != nil && errors.Is(edgeErr, errCompactRecoveryTargetUnchanged):
		adClassifyUnchangedTarget(&result, predecessor, successor)
	case recovery != nil && errors.Is(edgeErr, ErrCompactRecoveryAuthorizationInexact):
		adClassifyInexactAuthorization(&result, predecessor, successor)
	default:
		result.NonReconcilableError = fmt.Errorf("recovery edge fails outside the unchanged-target class and the pre-contract authorization class: %v", edgeErr)
	}
	return result
}

func adClassifyUnchangedTarget(result *compactRecoveryEdgeClassification, predecessor, successor CompactRecord) {
	recovery := successor.State.Recovery
	binding := adExactRecoveryBinding(predecessor, successor)
	switch {
	case recovery.MaintainerAuthorization == binding:
		result.Anomalies = []string{compactRecoveryEdgeUnchangedTarget}
	case adSchemaPrefixedAuthorization(recovery.MaintainerAuthorization):
		result.DispositionClass = compactContentMismatchedRecoveryAuthorizationClass
		result.NonReconcilableError = fmt.Errorf("unchanged target is not the sole anomaly; successor %q records a %s binding bound to different content, which is corruption rather than a pre-contract authorization", successor.State.LineageID, compactRecoveryAuthorizationSchema)
	default:
		repaired := adRepairedEdgeError(predecessor, successor, binding)
		if !errors.Is(repaired, errCompactRecoveryTargetUnchanged) {
			result.NonReconcilableError = fmt.Errorf("combined recovery anomalies do not re-derive exactly: %v", repaired)
			return
		}
		result.Anomalies = []string{compactRecoveryEdgeUnchangedTarget, compactRecoveryEdgeMalformedAuthorization}
		result.RecordedAuthorizationSHA256 = adTextSHA256(recovery.MaintainerAuthorization)
	}
}

func adClassifyInexactAuthorization(result *compactRecoveryEdgeClassification, predecessor, successor CompactRecord) {
	recovery := successor.State.Recovery
	if adSchemaPrefixedAuthorization(recovery.MaintainerAuthorization) {
		result.DispositionClass = compactContentMismatchedRecoveryAuthorizationClass
		result.NonReconcilableError = fmt.Errorf("successor %q records a %s binding bound to different content; that is corruption, not a pre-contract authorization", successor.State.LineageID, compactRecoveryAuthorizationSchema)
		return
	}
	repaired := adRepairedEdgeError(predecessor, successor, adExactRecoveryBinding(predecessor, successor))
	if repaired != nil {
		result.NonReconcilableError = fmt.Errorf("the pre-contract authorization is not the sole edge anomaly: %v", repaired)
		return
	}
	result.Anomalies = []string{compactRecoveryEdgeMalformedAuthorization}
	result.RecordedAuthorizationSHA256 = adTextSHA256(recovery.MaintainerAuthorization)
}

// adExactRecoveryBinding is the recovery authorization the successor would
// carry if it had bound its predecessor exactly.
func adExactRecoveryBinding(predecessor, successor CompactRecord) string {
	recovery := successor.State.Recovery
	return compactRecoveryAuthorizationBinding(predecessor.State.LineageID, predecessor.Revision,
		successor.State.InitialSnapshot.Identity, recovery.Actor, recovery.Reason)
}

// adRepairedEdgeError validates the edge again with the successor's recorded
// authorization replaced by binding.
func adRepairedEdgeError(predecessor, successor CompactRecord, binding string) error {
	state := successor.State
	recovery := *state.Recovery
	recovery.MaintainerAuthorization = binding
	state.Recovery = &recovery
	return validateCompactRecoveryEdge(predecessor, state)
}

func adSchemaPrefixedAuthorization(authorization string) bool {
	return strings.HasPrefix(authorization, compactRecoveryAuthorizationSchema)
}

func adTextSHA256(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// compactAbandonCommandText renders the exact `lsh review abandon`
// invocation for an entry that is eligible for operator abandonment,
// followed by the maintainer authorization the operator must supply.
func compactAbandonCommandText(repo, lineage string, eligibility CompactAbandonEligibility) string {
	return fmt.Sprintf("`lsh review abandon --cwd %s --lineage %q --expected-revision %q --reason %q --actor \"<actor>\" --maintainer-authorization \"<maintainer-authorization>\"`;"+
		" the abandonment moves the entry (and every entry listed in the binding) into the audited quarantine and rewrites nothing, so the recorded bytes survive exactly as persisted."+
		" --maintainer-authorization is exactly these lines, joined by LF, with no trailing newline, using the same --actor:\n%s",
		pathquote.Quote(repo), lineage, eligibility.Revision, CompactAbandonReasonOperatorDisposition,
		eligibility.Authorization(lineage, "<actor>", CompactAbandonReasonOperatorDisposition))
}
