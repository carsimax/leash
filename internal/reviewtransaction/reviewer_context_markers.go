package reviewtransaction

// Markers shared by the reviewer context renderer and the installed agent
// definitions. Each spelling is declared here and nowhere else.
const (
	ReviewerBindingMarker     = "LSH_REVIEW_BINDING"
	ReviewerContextMarker     = "LSH_REVIEW_CONTEXT"
	ReviewerContextTerminator = ReviewerContextMarker + "_END"
)
