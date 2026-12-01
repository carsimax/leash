// Package versions centralizes pinned external package versions.
//
// The agent runtime pins were removed here:
// gentle-ai no longer installs agent runtimes on the user's behalf (see
// agentInstallStep in internal/cli/run.go), and the display-only refusal
// commands that used to read these pins now advise "latest" instead, since a
// human runs them and a frozen version goes stale as soon as a newer release
// ships.
package versions

const Context7MCP = "2.2.5"

const GGAVersion = "2.10.1"
