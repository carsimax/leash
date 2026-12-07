package cli

import "github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"

// withInstallStateLock runs operation while holding the install state lock
// of homeDir. One non-blocking attempt is made; contention fails with
// "acquire install state lock: …" and operation does not run.
func withInstallStateLock(homeDir string, operation func() error) error {
	return statecoord.WithLock(homeDir, operation)
}
