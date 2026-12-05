package filecoord

import "errors"

// Sentinels for errors.Is. Every error this package returns is a pointer to
// one of the typed errors below and matches exactly one of these.
var (
	ErrBusy          = errors.New("file coordination lock is busy")
	ErrUnsupported   = errors.New("file coordination lock is unsupported")
	ErrInvalidRoot   = errors.New("file coordination lock root is invalid")
	ErrInvalidTarget = errors.New("file coordination target is invalid")
	ErrOperational   = errors.New("file coordination lock operation failed")
)

// BusyError reports that someone else holds the lock. Cause is the lock
// primitive's refusal; it is matched by errors.Is but not shown in the text.
type BusyError struct{ Cause error }

func (e *BusyError) Error() string   { return ErrBusy.Error() }
func (e *BusyError) Unwrap() []error { return withCause(ErrBusy, e.Cause) }

// UnsupportedError reports a platform without a lock backend. No supported
// platform produces it.
type UnsupportedError struct{}

func (*UnsupportedError) Error() string { return ErrUnsupported.Error() }
func (*UnsupportedError) Unwrap() error { return ErrUnsupported }

// InvalidRootError reports a lock root that is empty, relative or contains a
// NUL byte.
type InvalidRootError struct{}

func (*InvalidRootError) Error() string { return ErrInvalidRoot.Error() }
func (*InvalidRootError) Unwrap() error { return ErrInvalidRoot }

// InvalidTargetError reports a target that is empty, contains a NUL byte or
// cannot be made absolute.
type InvalidTargetError struct{}

func (*InvalidTargetError) Error() string { return ErrInvalidTarget.Error() }
func (*InvalidTargetError) Unwrap() error { return ErrInvalidTarget }

// OperationalError reports any other failure to take or release the lock.
// Cause is matched by errors.Is but not shown in the text.
type OperationalError struct{ Cause error }

func (e *OperationalError) Error() string   { return ErrOperational.Error() }
func (e *OperationalError) Unwrap() []error { return withCause(ErrOperational, e.Cause) }

// withCause builds an Unwrap list that never holds a nil element.
func withCause(sentinel, cause error) []error {
	if cause == nil {
		return []error{sentinel}
	}
	return []error{sentinel, cause}
}
