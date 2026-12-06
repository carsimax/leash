package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	// httpClient carries every GitHub request.
	httpClient = &http.Client{Timeout: 5 * time.Second}
	// ghLookPath finds the gh CLI, the last source of a token.
	ghLookPath = exec.LookPath
)

const githubAPI = "https://api.github.com"

// githubRelease is the part of a GitHub release object this package reads.
type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// resolveGitHubToken returns the first token found in GITHUB_TOKEN, GH_TOKEN
// and `gh auth token`, or "".
func resolveGitHubToken() string {
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(name)); token != "" {
			return token
		}
	}
	gh, err := ghLookPath("gh")
	if err != nil {
		return ""
	}
	output, err := exec.Command(gh, "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// githubGet performs one API request and returns the response of a 200. The
// caller closes the body. Every other status is an error naming owner/repo.
func githubGet(ctx context.Context, endpoint, owner, repo string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build github request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "lsh-update-check")
	if token := resolveGitHubToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github API request failed: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusForbidden:
		return nil, fmt.Errorf("github API rate limit exceeded (HTTP 403)")
	case http.StatusNotFound:
		return nil, fmt.Errorf("no releases found for %s/%s (HTTP 404)", owner, repo)
	default:
		return nil, fmt.Errorf("github API returned HTTP %d for %s/%s", resp.StatusCode, owner, repo)
	}
}

// fetchLatestRelease returns the release GitHub marks as the repository's
// latest.
func fetchLatestRelease(ctx context.Context, owner, repo string) (githubRelease, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", githubAPI, owner, repo)
	resp, err := githubGet(ctx, endpoint, owner, repo)
	if err != nil {
		return githubRelease{}, err
	}
	defer resp.Body.Close()

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return githubRelease{}, fmt.Errorf("decode github release: %w", err)
	}
	return release, nil
}

// fetchLatestReleaseMatchingPattern returns the first listed stable release
// whose tag matches tagPattern, following pagination until one is found.
func fetchLatestReleaseMatchingPattern(ctx context.Context, owner, repo, tagPattern string) (githubRelease, error) {
	pattern, err := regexp.Compile(tagPattern)
	if err != nil {
		return githubRelease{}, fmt.Errorf("compile release tag pattern for %s/%s: %w", owner, repo, err)
	}

	page := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=100", githubAPI, owner, repo)
	fetched := map[string]bool{}
	for page != "" {
		if fetched[page] {
			return githubRelease{}, fmt.Errorf("github releases pagination loop detected for %s/%s", owner, repo)
		}
		fetched[page] = true

		releases, next, err := fetchReleasePage(ctx, page, owner, repo)
		if err != nil {
			return githubRelease{}, err
		}
		for _, release := range releases {
			if release.Draft || release.Prerelease {
				continue
			}
			if pattern.MatchString(strings.TrimSpace(release.TagName)) {
				return release, nil
			}
		}
		page = next
	}
	return githubRelease{}, fmt.Errorf("no release matching %q found for %s/%s", tagPattern, owner, repo)
}

// fetchReleasePage returns the releases of one listing page and the URL of
// the next page, "" on the last one.
func fetchReleasePage(ctx context.Context, page, owner, repo string) ([]githubRelease, string, error) {
	resp, err := githubGet(ctx, page, owner, repo)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read github releases: %w", err)
	}
	releases, err := decodeReleaseList(body)
	if err != nil {
		return nil, "", fmt.Errorf("decode github releases: %w", err)
	}
	return releases, nextGitHubPage(resp.Header.Get("Link")), nil
}

// decodeReleaseList accepts a JSON array of releases, or one release object
// as a single-element list.
func decodeReleaseList(body []byte) ([]githubRelease, error) {
	var releases []githubRelease
	listErr := json.Unmarshal(body, &releases)
	if listErr == nil {
		return releases, nil
	}
	var single githubRelease
	if err := json.Unmarshal(body, &single); err != nil {
		return nil, listErr
	}
	return []githubRelease{single}, nil
}

// nextGitHubPage extracts the rel="next" target of a Link header, or "".
func nextGitHubPage(linkHeader string) string {
	for _, link := range strings.Split(linkHeader, ",") {
		target, params, _ := strings.Cut(link, ";")
		if !hasNextRel(params) {
			continue
		}
		target = strings.Trim(strings.TrimSpace(target), "<>")
		if parsed, err := url.Parse(target); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			return target
		}
	}
	return ""
}

func hasNextRel(params string) bool {
	for _, param := range strings.Split(params, ";") {
		if strings.TrimSpace(param) == `rel="next"` {
			return true
		}
	}
	return false
}
