package reviewtransaction

import "os"

// openReviewRepositoryContext opens an archived locator file for reading.
func openReviewRepositoryContext(path string) (*os.File, error) {
	return os.Open(path)
}
