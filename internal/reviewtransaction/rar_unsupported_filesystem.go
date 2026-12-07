package reviewtransaction

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// UnsupportedAuthorityFilesystemContinuation is the way out printed when the
// review authority cannot be kept private on the repository's filesystem.
const UnsupportedAuthorityFilesystemContinuation = "run `lsh review mode disable --scope global` to turn receipt-driven development off on this machine, or move the repository to a local NTFS or ReFS volume, then rerun the original command"

// UnsupportedAuthorityFilesystemError refuses an authority path on a
// filesystem that cannot keep review authority private. It always matches the
// generic unsafe-path sentinel.
type UnsupportedAuthorityFilesystemError struct {
	Path       string
	Filesystem string
	Remote     bool
	Reason     string
}

func (err *UnsupportedAuthorityFilesystemError) Error() string {
	path := pathquote.Quote(err.Path)
	var subject string
	switch {
	case err.Remote:
		subject = fmt.Sprintf("the review authority path %s is on a remote filesystem (an SMB/UNC share or mapped network drive)", path)
	case err.Filesystem != "":
		subject = fmt.Sprintf("the review authority path %s is on filesystem %q, which does not support persistent Windows ownership semantics", path, err.Filesystem)
	default:
		subject = fmt.Sprintf("the review authority path %s is on a filesystem whose ownership semantics cannot be proven", path)
	}
	if err.Reason != "" {
		subject = fmt.Sprintf("%s (%s)", subject, err.Reason)
	}
	return fmt.Sprintf("%s, so review authority cannot be kept private there; %s", subject, UnsupportedAuthorityFilesystemContinuation)
}

func (err *UnsupportedAuthorityFilesystemError) Unwrap() error { return errUnsafeRARAuthorityPath }
