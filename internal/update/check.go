package update

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// CheckAll checks every registered tool.
func CheckAll(ctx context.Context, currentVersion string, profile system.PlatformProfile) []UpdateResult {
	return CheckFiltered(ctx, currentVersion, profile, nil)
}

// CheckFiltered checks the registered tools named in toolNames, or all of
// them when the list is empty. Results follow registry order.
func CheckFiltered(ctx context.Context, currentVersion string, profile system.PlatformProfile, toolNames []string) []UpdateResult {
	targets := selectTools(toolNames)
	results := make([]UpdateResult, len(targets))

	var wg sync.WaitGroup
	for i, tool := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = checkSingleTool(ctx, tool, currentVersion, profile)
		}()
	}
	wg.Wait()
	return results
}

// selectTools returns the registry entries whose name is in names, or the
// whole registry when names is empty.
func selectTools(names []string) []ToolInfo {
	if len(names) == 0 {
		return Tools
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	var selected []ToolInfo
	for _, tool := range Tools {
		if wanted[tool.Name] {
			selected = append(selected, tool)
		}
	}
	return selected
}

// checkSingleTool detects the installed version and fetches the latest
// release at the same time, then classifies the tool.
func checkSingleTool(ctx context.Context, tool ToolInfo, currentBuildVersion string, profile system.PlatformProfile) UpdateResult {
	result := UpdateResult{Tool: tool, UpdateHint: updateHint(tool, profile)}

	detected := make(chan string, 1)
	go func() { detected <- detectInstalledVersion(ctx, tool, currentBuildVersion) }()
	release, err := fetchRelease(ctx, tool)
	result.InstalledVersion = <-detected

	if err != nil {
		result.Status = CheckFailed
		result.Err = err
		return result
	}
	result.LatestVersion = normalizeVersion(release.TagName)
	result.ReleaseURL = release.HTMLURL
	result.Status = classify(tool, result.InstalledVersion, result.LatestVersion)
	return result
}

// fetchRelease picks the release endpoint by whether the tool pins a tag
// pattern.
func fetchRelease(ctx context.Context, tool ToolInfo) (githubRelease, error) {
	if strings.TrimSpace(tool.ReleaseTagPattern) == "" {
		return fetchLatestRelease(ctx, tool.Owner, tool.Repo)
	}
	return fetchLatestReleaseMatchingPattern(ctx, tool.Owner, tool.Repo, tool.ReleaseTagPattern)
}

// classify turns an installed and a latest version into a status.
func classify(tool ToolInfo, installed, latest string) UpdateStatus {
	if installed == "" {
		return missingVersionStatus(tool)
	}
	local := normalizeVersion(installed)
	switch {
	case local == "dev":
		return DevBuild
	case !isSemver(local):
		return VersionUnknown
	default:
		return compareVersions(local, latest)
	}
}

// missingVersionStatus tells a tool that is absent from PATH apart from one
// that is present but did not report a version.
func missingVersionStatus(tool ToolInfo) UpdateStatus {
	if len(tool.DetectCmd) == 0 {
		return VersionUnknown
	}
	if _, err := lookPath(tool.DetectCmd[0]); err != nil {
		return NotInstalled
	}
	return VersionUnknown
}

// normalizeVersion strips spaces and one leading "v" and keeps the first
// N.N or N.N.N number when there is one.
func normalizeVersion(raw string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if number := versionNumber.FindString(trimmed); number != "" {
		return number
	}
	return trimmed
}

// isSemver reports whether v contains an N.N or N.N.N number.
func isSemver(v string) bool {
	return versionNumber.MatchString(v)
}

// compareVersions reports whether remote is newer than local.
func compareVersions(local, remote string) UpdateStatus {
	have, want := parseVersionParts(local), parseVersionParts(remote)
	for i := range have {
		if have[i] != want[i] {
			if have[i] < want[i] {
				return UpdateAvailable
			}
			return UpToDate
		}
	}
	return UpToDate
}

// parseVersionParts reads up to three dot-separated integers; a piece that
// is not a plain integer counts as 0.
func parseVersionParts(version string) [3]int {
	var parts [3]int
	for i, piece := range strings.SplitN(version, ".", 3) {
		if n, err := strconv.Atoi(piece); err == nil {
			parts[i] = n
		}
	}
	return parts
}
