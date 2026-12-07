package reviewtransaction

// CandidateRelation names how a gate verdict relates the candidate it
// evaluated to the candidate that was reviewed. The vocabulary is closed.
type CandidateRelation string

// ShadowRelation is the older name of CandidateRelation, kept as an alias so
// both names denote one type.
type ShadowRelation = CandidateRelation

const (
	ShadowRelationExact                 CandidateRelation = "exact"
	ShadowRelationCompatibleBaseAdvance CandidateRelation = "compatible_base_advance"
	ShadowRelationProvableContraction   CandidateRelation = "provable_contraction"
	ShadowRelationChanged               CandidateRelation = "changed"
	ShadowRelationUnrelated             CandidateRelation = "unrelated"
	ShadowRelationAmbiguous             CandidateRelation = "ambiguous"
	ShadowRelationUnknown               CandidateRelation = "unknown"
)
