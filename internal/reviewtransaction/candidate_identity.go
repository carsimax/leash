package reviewtransaction

// CandidateIdentity groups the values that together identify one frozen
// review candidate. It is a plain value with no behavior of its own.
type CandidateIdentity struct {
	RepositoryID            string
	BaseTree                string
	CandidateTree           string
	ChangedPathsModesDigest string
	PolicyHash              string
}
