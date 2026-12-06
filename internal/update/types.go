// Package update checks, read-only, whether the external tools lsh manages
// have a newer release than the installed one. lsh itself is never checked:
// it is built from source and updated by hand.
package update

// UpdateStatus is the outcome of one tool's check.
type UpdateStatus string

const (
	UpToDate        UpdateStatus = "up-to-date"
	UpdateAvailable UpdateStatus = "update-available"
	NotInstalled    UpdateStatus = "not-installed"
	VersionUnknown  UpdateStatus = "version-unknown"
	CheckFailed     UpdateStatus = "check-failed"
	DevBuild        UpdateStatus = "dev-build"
)

// InstallMethod names how a tool is installed and upgraded.
type InstallMethod string

// InstallBinary is a pre-built release binary downloaded by lsh.
const InstallBinary InstallMethod = "binary"

// ToolInfo describes one managed tool.
type ToolInfo struct {
	Name  string
	Owner string
	Repo  string
	// DetectCmd prints the installed version. Nil means the tool is built in
	// and its version is the caller's build version.
	DetectCmd     []string
	VersionPrefix string
	// ReleaseTagPattern selects the release channel by tag; blank means the
	// repository's latest release.
	ReleaseTagPattern string
	InstallMethod     InstallMethod
	// FallbackPaths lists where the binary may live when it is not on PATH.
	FallbackPaths func(homeDir string) []string
}

// UpdateResult is the check of one tool. Err is set only for CheckFailed.
type UpdateResult struct {
	Tool             ToolInfo
	InstalledVersion string
	LatestVersion    string
	Status           UpdateStatus
	ReleaseURL       string
	UpdateHint       string
	Err              error
}
