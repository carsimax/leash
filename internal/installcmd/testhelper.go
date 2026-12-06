package installcmd

// The hooks below live in a non-test file because tests of other packages
// call them. Each one replaces a package variable and returns a function that
// puts back the value held when the hook was called. Nothing is synchronized:
// tests that use them must not run in parallel with other users of the same
// variable.

// OverrideGoVersion replaces the function that reports the Go toolchain
// version.
func OverrideGoVersion(fn func() ([]byte, error)) (restore func()) {
	previous := cmdGoVersion
	cmdGoVersion = fn
	return func() { cmdGoVersion = previous }
}

// OverrideLookPath replaces the function that finds a binary on PATH.
func OverrideLookPath(fn func(string) (string, error)) (restore func()) {
	previous := cmdLookPath
	cmdLookPath = fn
	return func() { cmdLookPath = previous }
}

// OverrideGetenv replaces the function that reads an environment variable.
func OverrideGetenv(fn func(string) string) (restore func()) {
	previous := osGetenv
	osGetenv = fn
	return func() { osGetenv = previous }
}
