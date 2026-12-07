package reviewtransaction

import "io/fs"

// The two functions below are test-only seams. They live in a _test.go file so
// they exist only in test binaries of this package: the production build must
// offer no way to change how the owner-only RAR directory is created or how its
// private mode is judged. Their exported names let the external test package
// reach them.

// SetRARPrivateDirectoryPrimitivesForTest replaces the mkdir and chmod
// primitives used to create owner-only RAR directories. A nil argument keeps
// the current primitive. The returned function restores both previous values.
func SetRARPrivateDirectoryPrimitivesForTest(mkdir func(string, fs.FileMode) error, chmod func(string, fs.FileMode) error) func() {
	savedMkdir, savedChmod := rarPrivateDirectoryMkdir, rarPrivateDirectoryChmod
	if mkdir != nil {
		rarPrivateDirectoryMkdir = mkdir
	}
	if chmod != nil {
		rarPrivateDirectoryChmod = chmod
	}
	return func() {
		rarPrivateDirectoryMkdir, rarPrivateDirectoryChmod = savedMkdir, savedChmod
	}
}

// SetRARPrivateModeProbeForTest replaces the probe that reports whether a
// filesystem ignores POSIX private modes. A nil argument keeps the current
// probe. The returned function restores the previous value.
func SetRARPrivateModeProbeForTest(ineffective func(string) bool) func() {
	saved := rarPOSIXPrivateModeIneffective
	if ineffective != nil {
		rarPOSIXPrivateModeIneffective = ineffective
	}
	return func() {
		rarPOSIXPrivateModeIneffective = saved
	}
}
