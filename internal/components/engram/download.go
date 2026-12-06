package engram

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

const (
	engramRepoPath       = "Gentleman-Programming/engram"
	engramModule         = "github.com/Gentleman-Programming/engram"
	engramCommandPackage = engramModule + "/cmd/engram"
	engramAssetPrefix    = "engram_"
	githubAPIBaseURL     = "https://api.github.com"
	releasePageSize      = 20
	releasePageLimit     = 5
)

var engramReleaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// Seams of the download. Their default bodies are the only code that reaches
// the network or runs the Go toolchain.
var (
	engramHTTPClient    = &http.Client{Timeout: 5 * time.Minute}
	engramGitHubBaseURL = "https://github.com"

	engramInstallDirFn = engramInstallDir

	engramChecksumURLFn = engramChecksumURL

	engramGoInstallFn = engramGoInstallFromMain

	// engramGoInstallCmdFn runs `go install pkg`, fetching the module
	// directly instead of through the public proxy and checksum database.
	engramGoInstallCmdFn = func(pkg string) error {
		cmd := exec.Command("go", "install", pkg)
		cmd.Env = directFetchEnv(os.Environ())
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("go install %s: %w (output: %s)", pkg, err, strings.TrimSpace(string(output)))
		}
		return nil
	}

	// engramGoEnvFn returns the effective values of Go environment keys.
	engramGoEnvFn = func(keys ...string) (map[string]string, error) {
		output, err := exec.Command("go", append([]string{"env"}, keys...)...).Output()
		if err != nil {
			return nil, err
		}
		lines := strings.Split(strings.TrimRight(string(output), "\r\n"), "\n")
		values := make(map[string]string, len(keys))
		for i, key := range keys {
			if i < len(lines) {
				values[key] = strings.TrimSpace(lines[i])
			}
		}
		return values, nil
	}
)

// DownloadLatestBinary installs Engram and returns the path of the binary:
// the latest release with a verified checksum, or for the beta channel a
// build of the main branch.
func DownloadLatestBinary(profile system.PlatformProfile, isBeta bool) (string, error) {
	if isBeta {
		return engramGoInstallFn(engramCommandPackage + "@main")
	}
	version, err := latestEngramVersion()
	if err != nil {
		return "", fmt.Errorf("fetch latest engram version: %w", err)
	}
	installDir := engramInstallDirFn(profile.OS)
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return "", fmt.Errorf("create engram install dir %q: %w", installDir, err)
	}
	tempDir, err := os.MkdirTemp("", "engram-download-")
	if err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	archiveName := engramArchiveName(version, profile.OS, runtime.GOARCH)
	archivePath := filepath.Join(tempDir, archiveName)
	ctx := context.Background()
	digest, err := engramDownloadToFile(ctx, engramAssetURL(engramGitHubBaseURL, version, profile.OS, runtime.GOARCH), archivePath)
	if err != nil {
		return "", fmt.Errorf("download engram archive: %w", err)
	}
	if err := verifyArchiveChecksum(ctx, version, archiveName, digest); err != nil {
		return "", err
	}

	archive, err := os.Open(archivePath)
	if err != nil {
		return "", fmt.Errorf("open archive: %w", err)
	}
	defer archive.Close()
	binaryPath := filepath.Join(installDir, engramBinaryName)
	if err := extractTarGzBinary(archive, engramBinaryName, binaryPath); err != nil {
		return "", fmt.Errorf("extract engram tar.gz: %w", err)
	}
	return binaryPath, nil
}

// --- beta channel ---

// canonicalEngramGoInstallPackage restores the casing the module declares:
// `go install` rejects a path that differs from it.
func canonicalEngramGoInstallPackage(pkg string) string {
	if len(pkg) >= len(engramCommandPackage) && strings.EqualFold(pkg[:len(engramCommandPackage)], engramCommandPackage) {
		return engramCommandPackage + pkg[len(engramCommandPackage):]
	}
	return pkg
}

// engramGoInstallFromMain builds pkg with `go install` and returns where Go
// put the binary.
func engramGoInstallFromMain(pkg string) (string, error) {
	if err := engramGoInstallCmdFn(canonicalEngramGoInstallPackage(pkg)); err != nil {
		return "", err
	}
	env, err := engramGoEnvFn("GOBIN", "GOPATH")
	if err != nil {
		return "", fmt.Errorf("resolve go install bin dir: %w", err)
	}
	if bin := strings.TrimSpace(env["GOBIN"]); bin != "" {
		return filepath.Join(bin, engramBinaryName), nil
	}
	if gopath := strings.TrimSpace(env["GOPATH"]); gopath != "" {
		return filepath.Join(gopath, "bin", engramBinaryName), nil
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "go", "bin", engramBinaryName), nil
}

// directFetchEnv returns env with the Engram module added to the variables
// that keep Go away from the public proxy and checksum database.
func directFetchEnv(env []string) []string {
	out := slices.Clone(env)
	for _, key := range []string{"GONOSUMDB", "GOPRIVATE", "GONOPROXY"} {
		patterns := []string{}
		if current := os.Getenv(key); current != "" {
			patterns = strings.Split(current, ",")
		}
		if !slices.Contains(patterns, engramModule) {
			patterns = append(patterns, engramModule)
		}
		out = append(out, key+"="+strings.Join(patterns, ","))
	}
	return out
}

// --- release lookup ---

type engramRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     *[]struct {
		Name string `json:"name"`
	} `json:"assets"`
}

func (r engramRelease) hasBinaryAsset() bool {
	if r.Assets == nil {
		return false
	}
	for _, asset := range *r.Assets {
		if strings.HasPrefix(asset.Name, engramAssetPrefix) {
			return true
		}
	}
	return false
}

func (r engramRelease) version() (string, bool) {
	if !engramReleaseTag.MatchString(r.TagName) {
		return "", false
	}
	return strings.TrimPrefix(r.TagName, "v"), true
}

func githubAPIBase() string {
	if strings.Contains(engramGitHubBaseURL, "127.0.0.1") || strings.Contains(engramGitHubBaseURL, "localhost") {
		return engramGitHubBaseURL
	}
	return githubAPIBaseURL
}

func githubToken() string {
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		return token
	}
	return os.Getenv("GH_TOKEN")
}

func authRejected(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}

// githubGet sends an API request. The token goes to the API only, never to
// a download URL.
func githubGet(url, token string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return engramHTTPClient.Do(request)
}

// latestEngramVersion returns the newest core Engram release that has
// binaries. A token GitHub rejects is dropped and the request repeated once.
func latestEngramVersion() (string, error) {
	token := githubToken()
	release, status, err := fetchLatestRelease(token)
	if token != "" && authRejected(status) {
		release, _, err = fetchLatestRelease("")
	}
	if err != nil {
		return "", err
	}
	if version, ok := release.version(); ok && (release.Assets == nil || release.hasBinaryAsset()) {
		return version, nil
	}
	// The latest release can belong to another product of the repository.
	version, status, err := fetchLatestEngramVersionWithAssets(token)
	if token != "" && authRejected(status) {
		version, _, err = fetchLatestEngramVersionWithAssets("")
	}
	return version, err
}

func fetchLatestRelease(token string) (engramRelease, int, error) {
	var release engramRelease
	response, err := githubGet(fmt.Sprintf("%s/repos/%s/releases/latest", githubAPIBase(), engramRepoPath), token)
	if err != nil {
		return release, 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return release, response.StatusCode, fmt.Errorf("GitHub API returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return release, response.StatusCode, fmt.Errorf("decode release JSON: %w", err)
	}
	return release, response.StatusCode, nil
}

// fetchLatestEngramVersionWithAssets scans the release list for the first
// published release with an Engram binary and a plain version tag. It
// returns the version without its "v" and the last HTTP status.
func fetchLatestEngramVersionWithAssets(token string) (string, int, error) {
	status := 0
	for page := 1; page <= releasePageLimit; page++ {
		url := fmt.Sprintf("%s/repos/%s/releases?per_page=%d&page=%d", githubAPIBase(), engramRepoPath, releasePageSize, page)
		releases, pageStatus, err := fetchReleasePage(url, token)
		status = pageStatus
		if err != nil {
			return "", status, err
		}
		if len(releases) == 0 {
			break
		}
		for _, release := range releases {
			if release.Draft || release.Prerelease || !release.hasBinaryAsset() {
				continue
			}
			if version, ok := release.version(); ok {
				return version, status, nil
			}
		}
	}
	return "", status, errors.New("no engram release with downloadable binary assets found")
}

func fetchReleasePage(url, token string) ([]engramRelease, int, error) {
	response, err := githubGet(url, token)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, response.StatusCode, fmt.Errorf("GitHub releases API returned HTTP %d", response.StatusCode)
	}
	var releases []engramRelease
	if err := json.NewDecoder(response.Body).Decode(&releases); err != nil {
		return nil, response.StatusCode, fmt.Errorf("decode releases JSON: %w", err)
	}
	return releases, response.StatusCode, nil
}

// --- archive ---

// normalizeArch maps a GOARCH to the architectures releases are built for.
func normalizeArch(goarch string) string {
	switch goarch {
	case "386":
		return "amd64"
	case "arm":
		return "arm64"
	}
	return goarch
}

func engramArchiveName(version, goos, goarch string) string {
	return fmt.Sprintf("%s%s_%s_%s.tar.gz", engramAssetPrefix, version, goos, normalizeArch(goarch))
}

func engramAssetURL(baseURL, version, goos, goarch string) string {
	return fmt.Sprintf("%s/%s/releases/download/v%s/%s", baseURL, engramRepoPath, version, engramArchiveName(version, goos, goarch))
}

func engramChecksumURL(baseURL, version string) string {
	return fmt.Sprintf("%s/%s/releases/download/v%s/checksums.txt", baseURL, engramRepoPath, version)
}

// engramInstallDir returns /usr/local/bin when it is a writable directory,
// else ~/.local/bin. The operating system does not change the answer.
func engramInstallDir(_ string) string {
	const shared = "/usr/local/bin"
	if info, err := os.Stat(shared); err == nil && info.IsDir() && directoryWritable(shared) {
		return shared
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin")
}

func directoryWritable(dir string) bool {
	probe, err := os.CreateTemp(dir, ".lsh-write-probe-")
	if err != nil {
		return false
	}
	probe.Close()
	return os.Remove(probe.Name()) == nil
}

func httpGet(ctx context.Context, url string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return engramHTTPClient.Do(request)
}

// engramDownloadToFile saves url to outPath and returns the lower-case hex
// SHA-256 of the bytes that are on disk. Nothing is left at outPath when the
// download fails.
func engramDownloadToFile(ctx context.Context, url string, outPath string) (hexDigest string, err error) {
	response, err := httpGet(ctx, url)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: HTTP %d", url, response.StatusCode)
	}
	// The atomic writer would create a private parent; a download directory
	// stays traversable.
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", fmt.Errorf("create parent dir: %w", err)
	}
	written, err := filemerge.WriteStreamAtomic(outPath, response.Body, 0o644)
	if err != nil {
		return "", fmt.Errorf("write %s: %w", outPath, err)
	}
	return written.Digest, nil
}

// verifyArchiveChecksum compares digest with the release's checksums.txt.
// A release without a usable checksum is not installed.
func verifyArchiveChecksum(ctx context.Context, version, archiveName, digest string) error {
	listing, err := fetchChecksums(ctx, engramChecksumURLFn(engramGitHubBaseURL, version))
	if err != nil {
		return fmt.Errorf("checksum verification failed: checksums.txt unavailable: %w", err)
	}
	expected, err := engramExpectedChecksumFor(listing, archiveName)
	if err != nil {
		return fmt.Errorf("checksum verification failed: %w", err)
	}
	if expected != digest {
		return fmt.Errorf("checksum mismatch for %s:\n  expected: %s\n  got:      %s", archiveName, expected, digest)
	}
	return nil
}

func fetchChecksums(ctx context.Context, url string) (string, error) {
	response, err := httpGet(ctx, url)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksums.txt: HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	return string(body), err
}

// engramExpectedChecksumFor returns the digest listed for filename in a
// "<digest>  <name>" listing.
func engramExpectedChecksumFor(content, filename string) (string, error) {
	for _, line := range strings.Split(content, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == filename {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("%q not listed in checksums.txt", filename)
}

// extractTarGzBinary writes the first regular entry named binaryName of a
// gzip-compressed tar stream to outPath as an executable.
func extractTarGzBinary(archive io.Reader, binaryName, outPath string) error {
	unzipped, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("open gzip: %w", err)
	}
	defer unzipped.Close()
	entries := tar.NewReader(unzipped)
	for {
		header, err := entries.Next()
		if err == io.EOF {
			return fmt.Errorf("binary %q not found in archive", binaryName)
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}
		if header.Typeflag == tar.TypeReg && filepath.Base(header.Name) == binaryName {
			return writeExecutable(entries, outPath)
		}
	}
}

// writeExecutable replaces outPath atomically with the bytes of r, mode
// 0755. A failed copy leaves outPath as it was.
func writeExecutable(r io.Reader, outPath string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	if _, err := filemerge.WriteStreamAtomic(outPath, r, 0o755); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}

// downloadAndExtractTarGz fetches a tar.gz and extracts binaryName from the
// response stream to outPath.
func downloadAndExtractTarGz(url, binaryName, outPath string) error {
	response, err := httpGet(context.Background(), url)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", url, response.StatusCode)
	}
	return extractTarGzBinary(response.Body, binaryName, outPath)
}
