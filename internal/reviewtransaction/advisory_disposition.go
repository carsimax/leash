package reviewtransaction

import "sort"

// AdvisoryDisposition names how a non-blocking finding is routed.
type AdvisoryDisposition string

const (
	AdvisoryInformational AdvisoryDisposition = "informational"
	AdvisoryFollowUp      AdvisoryDisposition = "follow_up"
	AdvisoryRefuted       AdvisoryDisposition = "refuted"
)

// AdvisoryStatement accompanies the advisory findings of an approved review.
const AdvisoryStatement = "This review is approved and its receipt stands. Every finding listed here is non-blocking: none opened a correction, none reopens this review, and no correction transition is offered for this candidate. Treat them as separate later work, never as a reason to re-run review on this candidate."

// NonBlockingStatement accompanies the non-blocking findings of a review that
// stopped for correction or escalation.
const NonBlockingStatement = "Every finding listed here is non-blocking: it is not a finding to correct and not an unresolved finding that stopped this review, and it needs no correction in this review. A `follow_up` finding is separate later work; a `refuted` finding needs none."

// AdvisoryFinding is one non-blocking finding of an approved review.
type AdvisoryFinding struct {
	ID          string              `json:"id"`
	Lens        string              `json:"lens,omitempty"`
	Location    string              `json:"location,omitempty"`
	Severity    string              `json:"severity"`
	Disposition AdvisoryDisposition `json:"disposition"`
}

// AdvisoryFindingSet is the advisory projection published with an approval.
type AdvisoryFindingSet struct {
	Statement string            `json:"statement"`
	Findings  []AdvisoryFinding `json:"findings"`
}

// NonBlockingFinding is one finding of a stopped review that needs no
// correction in that review.
type NonBlockingFinding struct {
	ID          string              `json:"id"`
	Lens        string              `json:"lens,omitempty"`
	Location    string              `json:"location,omitempty"`
	Severity    string              `json:"severity"`
	Disposition AdvisoryDisposition `json:"disposition"`
	Claim       string              `json:"claim"`
}

// NonBlockingFindingSet is the non-blocking projection published in status.
type NonBlockingFindingSet struct {
	Statement string               `json:"statement"`
	Findings  []NonBlockingFinding `json:"findings"`
}

// advisoryDisposition maps a decided outcome to its non-blocking routing.
func advisoryDisposition(finding Finding, outcome EvidenceOutcome) (AdvisoryDisposition, bool) {
	switch outcome {
	case OutcomeInfo:
		if isSevereSeverity(finding.Severity) {
			return AdvisoryFollowUp, true
		}
		return AdvisoryInformational, true
	case OutcomeRefuted:
		return AdvisoryRefuted, true
	default:
		return "", false
	}
}

// nonBlockingFindingsOf selects every view finding that is not a finding to
// correct and whose outcome has a non-blocking routing, sorted by ID.
func nonBlockingFindingsOf(view CompactReviewView) []NonBlockingFinding {
	fix := stringSet(view.FixFindingIDs)
	selected := make([]NonBlockingFinding, 0)
	for _, finding := range view.Findings {
		if _, blocks := fix[finding.ID]; blocks {
			continue
		}
		disposition, ok := advisoryDisposition(finding, view.Outcomes[finding.ID])
		if !ok {
			continue
		}
		selected = append(selected, NonBlockingFinding{
			ID:          finding.ID,
			Lens:        finding.Lens,
			Location:    finding.Location,
			Severity:    finding.Severity,
			Disposition: disposition,
			Claim:       finding.Claim,
		})
	}
	sort.Slice(selected, func(left, right int) bool { return selected[left].ID < selected[right].ID })
	return selected
}

// AdvisoryFindings projects the non-blocking findings of an approved review.
// It returns nil when the state is not approved or nothing is selected.
func AdvisoryFindings(state CompactState) []AdvisoryFinding {
	if state.State != StateApproved {
		return nil
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return nil
	}
	selected := nonBlockingFindingsOf(view)
	if len(selected) == 0 {
		return nil
	}
	findings := make([]AdvisoryFinding, 0, len(selected))
	for _, finding := range selected {
		findings = append(findings, AdvisoryFinding{
			ID:          finding.ID,
			Lens:        finding.Lens,
			Location:    finding.Location,
			Severity:    finding.Severity,
			Disposition: finding.Disposition,
		})
	}
	return findings
}

// AdvisoryFindingSetFor wraps AdvisoryFindings with its statement, or returns
// nil when there is nothing to publish.
func AdvisoryFindingSetFor(state CompactState) *AdvisoryFindingSet {
	findings := AdvisoryFindings(state)
	if len(findings) == 0 {
		return nil
	}
	return &AdvisoryFindingSet{Statement: AdvisoryStatement, Findings: findings}
}

// NonBlockingFindingSetFor projects the non-blocking findings of a review
// that stopped for correction or escalation. The list is explicitly empty
// when every finding blocks.
func NonBlockingFindingSetFor(state CompactState) *NonBlockingFindingSet {
	if state.State != StateCorrectionRequired && state.State != StateEscalated {
		return nil
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return nil
	}
	return &NonBlockingFindingSet{Statement: NonBlockingStatement, Findings: nonBlockingFindingsOf(view)}
}
