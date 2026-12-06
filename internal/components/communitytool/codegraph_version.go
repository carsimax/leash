package communitytool

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// codeGraphUpstreamVersion is the CodeGraph release whose target names lsh
// is written against.
const codeGraphUpstreamVersion = "1.4.1"

const (
	versionProbeDeadline = 10 * time.Second
	versionProbePipeWait = 2 * time.Second
)

var codeGraphVersionPattern = regexp.MustCompile(`\d+(?:\.\d+)+`)

// codeGraphInstalledVersion asks the CLI at cliPath for its version. Tests
// replace it; this default body is the only place that starts the CLI.
var codeGraphInstalledVersion = func(cliPath string) (string, bool) {
	if strings.TrimSpace(cliPath) == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), versionProbeDeadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, cliPath, "--version")
	cmd.WaitDelay = versionProbePipeWait
	output, err := cmd.CombinedOutput()
	if err != nil && strings.TrimSpace(string(output)) == "" {
		return "", false
	}
	return parseCodeGraphVersion(string(output))
}

// parseCodeGraphVersion returns the first dotted number in output.
func parseCodeGraphVersion(output string) (string, bool) {
	version := codeGraphVersionPattern.FindString(output)
	return version, version != ""
}

// codeGraphVersionLess reports whether version a is older than b. Missing
// components count as zero.
func codeGraphVersionLess(a, b string) bool {
	left, right := versionComponents(a), versionComponents(b)
	for i := 0; i < len(left) || i < len(right); i++ {
		l, r := componentAt(left, i), componentAt(right, i)
		if l != r {
			return l < r
		}
	}
	return false
}

// versionComponents reads the leading numeric components of a version.
func versionComponents(version string) []int {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	var components []int
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		components = append(components, n)
	}
	return components
}

func componentAt(components []int, i int) int {
	if i < len(components) {
		return components[i]
	}
	return 0
}
