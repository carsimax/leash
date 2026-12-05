package system

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Dependency is one prerequisite tool and what detection found out about it.
type Dependency struct {
	Name        string
	Required    bool
	MinVersion  string
	DetectCmd   []string
	Installed   bool
	Version     string
	InstallHint string
}

// DependencyReport is the detection result for all prerequisites.
type DependencyReport struct {
	Dependencies    []Dependency
	AllPresent      bool
	MissingRequired []string
	MissingOptional []string
}

var (
	versionPattern   = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)
	goVersionPattern = regexp.MustCompile(`go(\d+\.\d+(?:\.\d+)?)`)
)

func defineDependencies(profile PlatformProfile) []Dependency {
	dep := func(name string, required bool, minVersion string, versionArg string) Dependency {
		return Dependency{
			Name:        name,
			Required:    required,
			MinVersion:  minVersion,
			DetectCmd:   []string{name, versionArg},
			InstallHint: InstallHintForDep(name, profile),
		}
	}
	return []Dependency{
		dep("git", true, "", "--version"),
		dep("curl", true, "", "--version"),
		dep("node", true, "18.0.0", "--version"),
		dep("npm", true, "", "--version"),
		dep("go", false, "", "version"),
	}
}

// DetectDependencies probes the prerequisite tools and summarises what is
// missing. When the caller supplies its own Engram binary nothing is probed
// and everything counts as present.
func DetectDependencies(ctx context.Context, profile PlatformProfile) DependencyReport {
	if probesDisabled() {
		return DependencyReport{AllPresent: true}
	}

	deps := defineDependencies(profile)
	// The version commands of node and npm start slowly, so the probes run
	// side by side; each goroutine writes only its own element.
	var wg sync.WaitGroup
	for i := range deps {
		wg.Go(func() { deps[i] = detectSingleDep(ctx, deps[i]) })
	}
	wg.Wait()

	report := DependencyReport{Dependencies: deps, AllPresent: true}
	for _, dep := range deps {
		switch {
		case dep.Installed:
		case dep.Required:
			report.AllPresent = false
			report.MissingRequired = append(report.MissingRequired, dep.Name)
		default:
			report.MissingOptional = append(report.MissingOptional, dep.Name)
		}
	}
	return report
}

// detectSingleDep fills in Installed and Version. A tool found on PATH counts
// as installed even when its version command fails; it only stops counting
// when a detected version is below MinVersion.
func detectSingleDep(ctx context.Context, dep Dependency) Dependency {
	if len(dep.DetectCmd) == 0 {
		return dep
	}
	path, err := exec.LookPath(dep.DetectCmd[0])
	if err != nil {
		return dep
	}
	dep.Installed = true

	out, err := probe(ctx, path, dep.DetectCmd[1:]...)
	if err != nil {
		return dep
	}
	dep.Version = parseVersion(dep.Name, string(out))
	if dep.MinVersion != "" && dep.Version != "" && !versionAtLeast(dep.Version, dep.MinVersion) {
		dep.Installed = false
	}
	return dep
}

// parseVersion extracts the first two- or three-part version number from a
// version command's output. For go, a number glued to "go" (as in go1.22.5)
// wins over any earlier number.
func parseVersion(name, output string) string {
	output = strings.TrimSpace(output)
	if output == "" {
		return ""
	}
	if name == "go" {
		if match := goVersionPattern.FindStringSubmatch(output); match != nil {
			return match[1]
		}
	}
	return versionPattern.FindString(output)
}

func versionAtLeast(version, minVersion string) bool {
	have, want := parseVersionParts(version), parseVersionParts(minVersion)
	for i := range have {
		if have[i] != want[i] {
			return have[i] > want[i]
		}
	}
	return true
}

// parseVersionParts splits at the first two dots; a missing or non-numeric
// piece is 0.
func parseVersionParts(version string) [3]int {
	var parts [3]int
	for i, piece := range strings.SplitN(version, ".", len(parts)) {
		parts[i], _ = strconv.Atoi(piece)
	}
	return parts
}
