package reviewtransaction

// storeLockCoordinationBytes records the length of the byte range a retired
// Windows lock primitive used to claim on the store lock file. No code reads
// it; it is kept as a record of that range.
const storeLockCoordinationBytes int64 = 1
