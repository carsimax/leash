package reviewtransaction

import "fmt"

// CompactRevisionConflictError is the compare-and-set loss of a guarded
// compact write: the store lock was held, the current record was read, and
// its revision differed from the one the caller expected. It is produced
// directly in front of the only write, so it proves that no write happened.
// Other ErrConcurrentUpdate refusals (lock contention, preconditions) carry
// no such proof; callers tell them apart with errors.As.
type CompactRevisionConflictError struct {
	LineageID string
	Expected  string
	Current   string
}

func (e *CompactRevisionConflictError) Error() string {
	return fmt.Sprintf("%s: expected compact revision %q, current %q", ErrConcurrentUpdate.Error(), e.Expected, e.Current)
}

// Unwrap makes the conflict match ErrConcurrentUpdate.
func (e *CompactRevisionConflictError) Unwrap() error {
	return ErrConcurrentUpdate
}
