package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// The contract tests are in the internal package: the HTTP client, the
// command launcher, the PATH lookup and the home lookup can only be replaced
// through the package's unexported variables.

const (
	contractHelperEnv   = "LSH_CONTRACT_UPDATE_HELPER"
	contractHelperOut   = "LSH_CONTRACT_UPDATE_OUTPUT"
	contractHelperExit  = "LSH_CONTRACT_UPDATE_EXIT"
	contractEngramList  = "https://api.github.com/repos/Gentleman-Programming/engram/releases?per_page=100"
	contractEngramHint  = "lsh upgrade (downloads pre-built binary)"
	contractManualLine  = "lsh is updated manually: git pull && go install ./cmd/lsh\n"
	contractTagPattern  = `^v[0-9]+\.[0-9]+\.[0-9]+$`
	contractReleasePage = "https://github.com/Gentleman-Programming/engram/releases/tag/"
)

var contractProfile = system.PlatformProfile{OS: "darwin", Supported: true}

// TestContractUpdateHelper stands in for a detected tool: it prints the
// requested output and exits with the requested status. It does nothing
// unless the tests re-execute the test binary with the helper variable set.
func TestContractUpdateHelper(t *testing.T) {
	if os.Getenv(contractHelperEnv) != "1" {
		return
	}
	fmt.Fprint(os.Stdout, os.Getenv(contractHelperOut))
	if os.Getenv(contractHelperExit) == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}

type contractReply struct {
	status int
	body   string
	link   string
	err    error
}

// contractGitHub answers GitHub API requests in memory; nothing reaches the network.
type contractGitHub struct {
	mu       sync.Mutex
	replies  map[string]contractReply
	requests []*http.Request
}

func (g *contractGitHub) RoundTrip(req *http.Request) (*http.Response, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, req)
	reply, ok := g.replies[req.URL.String()]
	if !ok {
		reply = contractReply{status: http.StatusTeapot}
	}
	if reply.err != nil {
		return nil, reply.err
	}
	header := make(http.Header)
	if reply.link != "" {
		header.Set("Link", reply.link)
	}
	return &http.Response{StatusCode: reply.status, Header: header, Body: io.NopCloser(strings.NewReader(reply.body)), Request: req}, nil
}

func (g *contractGitHub) urls() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, 0, len(g.requests))
	for _, r := range g.requests {
		out = append(out, r.URL.String())
	}
	return out
}

type contractCall struct {
	name string
	args []string
}

// contractWorld isolates every seam of the package for one test.
type contractWorld struct {
	t      *testing.T
	github *contractGitHub
	mu     sync.Mutex
	calls  []contractCall
	// installed tool: path "" means not on PATH.
	path   string
	output string
	fail   bool
}

func newContractWorld(t *testing.T) *contractWorld {
	t.Helper()
	w := &contractWorld{t: t, github: &contractGitHub{replies: map[string]contractReply{}}}
	origClient, origExec, origLook, origHome, origStat, origGh := httpClient, execCommand, lookPath, userHomeDir, osStat, ghLookPath
	t.Cleanup(func() {
		httpClient, execCommand, lookPath, userHomeDir, osStat, ghLookPath = origClient, origExec, origLook, origHome, origStat, origGh
	})
	httpClient = &http.Client{Transport: w.github}
	ghLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	home := t.TempDir()
	userHomeDir = func() (string, error) { return home, nil }
	lookPath = func(name string) (string, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.path == "" {
			return "", exec.ErrNotFound
		}
		return w.path, nil
	}
	execCommand = func(name string, args ...string) *exec.Cmd {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.calls = append(w.calls, contractCall{name, append([]string(nil), args...)})
		cmd := exec.Command(os.Args[0], "-test.run=^TestContractUpdateHelper$")
		exit := "0"
		if w.fail {
			exit = "1"
		}
		cmd.Env = append(os.Environ(), contractHelperEnv+"=1", contractHelperOut+"="+w.output, contractHelperExit+"="+exit)
		return cmd
	}
	t.Setenv("HOME", home)
	t.Setenv("LSH_HOME", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	return w
}

func (w *contractWorld) installed(path, output string) {
	w.path, w.output = path, output
}

func (w *contractWorld) releases(body string) {
	w.github.replies[contractEngramList] = contractReply{status: http.StatusOK, body: body}
}

func contractRelease(tag string) string {
	return fmt.Sprintf(`{"tag_name":%q,"html_url":%q}`, tag, contractReleasePage+strings.TrimSpace(tag))
}

func (w *contractWorld) checkEngram() UpdateResult {
	w.t.Helper()
	results := CheckAll(context.Background(), "9.9.9", contractProfile)
	if len(results) != 1 || results[0].Tool.Name != "engram" {
		w.t.Fatalf("CheckAll = %+v, want one engram result", results)
	}
	return results[0]
}

func TestContractConstantsAndRegistry(t *testing.T) {
	for got, want := range map[UpdateStatus]string{
		UpToDate: "up-to-date", UpdateAvailable: "update-available", NotInstalled: "not-installed",
		VersionUnknown: "version-unknown", CheckFailed: "check-failed", DevBuild: "dev-build",
	} {
		if string(got) != want {
			t.Errorf("status %q, want %q", got, want)
		}
	}
	if InstallBinary != "binary" {
		t.Errorf("InstallBinary = %q", InstallBinary)
	}
	if LshManualUpdateHint != "git pull && go install ./cmd/lsh" {
		t.Errorf("LshManualUpdateHint = %q", LshManualUpdateHint)
	}
	if UpdateCheckTTL != 6*time.Hour {
		t.Errorf("UpdateCheckTTL = %v", UpdateCheckTTL)
	}
	if CheckCompleted != 0 || CheckSkipped != 1 || CheckUnsuccessful != 2 {
		t.Errorf("CheckState values = %d %d %d", CheckCompleted, CheckSkipped, CheckUnsuccessful)
	}
	if len(Tools) != 1 {
		t.Fatalf("Tools has %d entries, want engram only", len(Tools))
	}
	tool := Tools[0]
	if tool.Name != "engram" || tool.Owner != "Gentleman-Programming" || tool.Repo != "engram" ||
		!reflect.DeepEqual(tool.DetectCmd, []string{"engram", "version"}) || tool.VersionPrefix != "v" ||
		tool.ReleaseTagPattern != contractTagPattern || tool.InstallMethod != InstallBinary {
		t.Fatalf("engram registry entry = %+v", tool)
	}
	if got := tool.FallbackPaths(""); got != nil {
		t.Errorf("FallbackPaths(\"\") = %v, want nil", got)
	}
	if got := tool.FallbackPaths("/h"); !reflect.DeepEqual(got, []string{"/h/.local/bin/engram"}) {
		t.Errorf("FallbackPaths(/h) = %v", got)
	}
}

func TestContractCheckFilteredSelectsByName(t *testing.T) {
	w := newContractWorld(t)
	w.installed("/usr/local/bin/engram", "engram version 1.0.0")
	w.releases("[" + contractRelease("v1.0.0") + "]")
	ctx := context.Background()
	for _, tc := range []struct {
		names []string
		want  int
	}{
		{nil, 1}, {[]string{}, 1}, {[]string{"engram"}, 1}, {[]string{"nope", "engram", "engram"}, 1},
		{[]string{"nope"}, 0}, {[]string{"Engram"}, 0}, {[]string{"lsh"}, 0},
	} {
		got := CheckFiltered(ctx, "1.0.0", contractProfile, tc.names)
		if got == nil || len(got) != tc.want {
			t.Errorf("CheckFiltered(%v) = %+v, want a non-nil slice of %d", tc.names, got, tc.want)
		}
	}
	before := len(w.github.urls())
	CheckFiltered(ctx, "1.0.0", contractProfile, []string{"nope"})
	if len(w.github.urls()) != before {
		t.Error("a filter matching no tool still reached GitHub")
	}
}

func TestContractRequestShapeAndToken(t *testing.T) {
	for _, tc := range []struct {
		name, github, gh, want string
	}{
		{"no token", "", "", ""},
		{"GITHUB_TOKEN", "  tok-a\n", "tok-b", "Bearer tok-a"},
		{"GH_TOKEN when GITHUB_TOKEN is blank", "   ", "tok-b", "Bearer tok-b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newContractWorld(t)
			t.Setenv("GITHUB_TOKEN", tc.github)
			t.Setenv("GH_TOKEN", tc.gh)
			w.releases("[" + contractRelease("v1.0.0") + "]")
			w.checkEngram()
			if got := w.github.urls(); !reflect.DeepEqual(got, []string{contractEngramList}) {
				t.Fatalf("requests = %v", got)
			}
			req := w.github.requests[0]
			if req.Method != http.MethodGet || req.Header.Get("Accept") != "application/vnd.github+json" || req.Header.Get("User-Agent") != "lsh-update-check" {
				t.Fatalf("request = %s %v", req.Method, req.Header)
			}
			if got := req.Header.Get("Authorization"); got != tc.want {
				t.Fatalf("Authorization = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContractTokenFromGhCLI(t *testing.T) {
	w := newContractWorld(t)
	dir := t.TempDir()
	record := filepath.Join(dir, "args")
	script := filepath.Join(dir, "gh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\" > '"+record+"'\necho '  cli-token  '\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	asked := ""
	ghLookPath = func(name string) (string, error) { asked = name; return script, nil }
	if got := resolveGitHubToken(); got != "cli-token" {
		t.Fatalf("resolveGitHubToken = %q, want the trimmed CLI output", got)
	}
	if args, _ := os.ReadFile(record); asked != "gh" || strings.TrimSpace(string(args)) != "auth token" {
		t.Fatalf("looked up %q and ran with %q; want gh auth token", asked, args)
	}
	// The environment wins without consulting the CLI.
	asked = ""
	t.Setenv("GH_TOKEN", "env-token")
	if got := resolveGitHubToken(); got != "env-token" || asked != "" {
		t.Fatalf("resolveGitHubToken = %q (gh looked up: %q)", got, asked)
	}
	// A failing or silent CLI yields no token.
	t.Setenv("GH_TOKEN", "")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ignored\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := resolveGitHubToken(); got != "" {
		t.Fatalf("failing gh produced token %q", got)
	}
	_ = w
}

func TestContractReleaseSelection(t *testing.T) {
	w := newContractWorld(t)
	w.installed("/usr/local/bin/engram", "1.0.0")
	w.releases(`[
		{"tag_name":"v9.0.0","html_url":"u-draft","draft":true},
		{"tag_name":"v8.0.0","html_url":"u-pre","prerelease":true},
		{"tag_name":"v7.0.0-rc1","html_url":"u-rc"},
		{"tag_name":"cli-v6.0.0","html_url":"u-other-channel"},
		{"tag_name":"7.0.0","html_url":"u-no-prefix"},
		{"tag_name":" v1.4.0 ","html_url":"u-first"},
		{"tag_name":"v2.0.0","html_url":"u-higher-but-later"}
	]`)
	r := w.checkEngram()
	// The first stable matching tag in listing order wins, not the highest version.
	if r.LatestVersion != "1.4.0" || r.ReleaseURL != "u-first" || r.Status != UpdateAvailable || r.Err != nil {
		t.Fatalf("result = %+v", r)
	}
}

func TestContractReleasePagination(t *testing.T) {
	page2 := "https://api.github.com/repos/Gentleman-Programming/engram/releases?per_page=100&page=2"
	w := newContractWorld(t)
	w.installed("/usr/local/bin/engram", "1.0.0")
	w.github.replies[contractEngramList] = contractReply{status: 200, body: `[{"tag_name":"nightly","html_url":"n"}]`,
		link: `<https://api.github.com/x?page=9>; rel="last", <` + page2 + `>; rel="next"`}
	w.github.replies[page2] = contractReply{status: 200, body: "[" + contractRelease("v1.1.0") + "]"}
	if r := w.checkEngram(); r.LatestVersion != "1.1.0" || r.Status != UpdateAvailable {
		t.Fatalf("result = %+v", r)
	}
	if got := w.github.urls(); !reflect.DeepEqual(got, []string{contractEngramList, page2}) {
		t.Fatalf("requests = %v", got)
	}

	// A page that points back at an already fetched page is an error.
	w = newContractWorld(t)
	w.github.replies[contractEngramList] = contractReply{status: 200, body: `[]`, link: `<` + page2 + `>; rel="next"`}
	w.github.replies[page2] = contractReply{status: 200, body: `[]`, link: `<` + contractEngramList + `>; rel="next"`}
	r := w.checkEngram()
	if r.Status != CheckFailed || r.Err == nil || r.Err.Error() != "github releases pagination loop detected for Gentleman-Programming/engram" {
		t.Fatalf("loop result = %+v", r)
	}

	// Running out of pages without a match.
	w = newContractWorld(t)
	w.releases(`[{"tag_name":"nightly"}]`)
	r = w.checkEngram()
	want := `no release matching "^v[0-9]+\\.[0-9]+\\.[0-9]+$" found for Gentleman-Programming/engram`
	if r.Status != CheckFailed || r.Err == nil || r.Err.Error() != want {
		t.Fatalf("no match result = %+v, want %s", r, want)
	}
}

func TestContractNextGitHubPage(t *testing.T) {
	for _, tc := range []struct{ header, want string }{
		{"", ""},
		{`<https://h/a?page=2>; rel="next"`, "https://h/a?page=2"},
		{`<https://h/a?page=1>; rel="prev", <https://h/a?page=3>; rel="next", <https://h/a?page=9>; rel="last"`, "https://h/a?page=3"},
		{`<https://h/a?page=2>; type="x"; rel="next"`, "https://h/a?page=2"},
		{` <https://h/a?page=2> ;  rel="next" `, "https://h/a?page=2"},
		{`<https://h/a?page=2>; rel=next`, ""},
		{`<https://h/a?page=2>; rel="next prev"`, ""},
		{`<https://h/a?page=2>`, ""},
		{`</relative?page=2>; rel="next"`, ""},
		{`</relative>; rel="next", <https://h/b>; rel="next"`, "https://h/b"},
	} {
		if got := nextGitHubPage(tc.header); got != tc.want {
			t.Errorf("nextGitHubPage(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestContractFetchFailures(t *testing.T) {
	boom := errors.New("dial refused")
	for _, tc := range []struct {
		name  string
		reply contractReply
		want  string
		exact bool
	}{
		{"rate limit", contractReply{status: 403}, "github API rate limit exceeded (HTTP 403)", true},
		{"not found", contractReply{status: 404}, "no releases found for Gentleman-Programming/engram (HTTP 404)", true},
		{"server error", contractReply{status: 500}, "github API returned HTTP 500 for Gentleman-Programming/engram", true},
		{"another 2xx status is not success", contractReply{status: 204}, "github API returned HTTP 204 for Gentleman-Programming/engram", true},
		{"transport", contractReply{err: boom}, "github API request failed: ", false},
		{"body is not json", contractReply{status: 200, body: "<html>"}, "decode github releases: ", false},
		{"body is a string", contractReply{status: 200, body: `"x"`}, "decode github releases: ", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newContractWorld(t)
			w.installed("/usr/local/bin/engram", "engram version 1.2.3")
			w.github.replies[contractEngramList] = tc.reply
			r := w.checkEngram()
			if r.Status != CheckFailed || r.Err == nil {
				t.Fatalf("result = %+v", r)
			}
			if tc.exact && r.Err.Error() != tc.want || !strings.HasPrefix(r.Err.Error(), tc.want) {
				t.Fatalf("Err = %q, want %q", r.Err, tc.want)
			}
			if tc.reply.err != nil && !errors.Is(r.Err, boom) {
				t.Fatal("the transport error is not wrapped")
			}
			// Local facts are still reported.
			if r.InstalledVersion != "1.2.3" || r.LatestVersion != "" || r.ReleaseURL != "" || r.UpdateHint != contractEngramHint {
				t.Fatalf("result = %+v", r)
			}
		})
	}
}

func TestContractSingleObjectListingIsAccepted(t *testing.T) {
	w := newContractWorld(t)
	w.installed("/usr/local/bin/engram", "1.0.0")
	w.releases(contractRelease("v1.0.1"))
	if r := w.checkEngram(); r.LatestVersion != "1.0.1" || r.Status != UpdateAvailable {
		t.Fatalf("result = %+v", r)
	}
}

func TestContractStatusFromInstalledVersion(t *testing.T) {
	for _, tc := range []struct {
		name, path, output string
		fail               bool
		latest             string
		wantInstalled      string
		want               UpdateStatus
	}{
		{"older", "/usr/local/bin/engram", "engram version 1.9.0", false, "v1.10.0", "1.9.0", UpdateAvailable},
		{"equal", "/usr/local/bin/engram", "v1.10.0", false, "v1.10.0", "1.10.0", UpToDate},
		{"newer", "/usr/local/bin/engram", "2.0.0", false, "v1.10.0", "2.0.0", UpToDate},
		{"two-part version equals x.y.0", "/usr/local/bin/engram", "engram 1.10", false, "v1.10.0", "1.10", UpToDate},
		{"two-part version below a patch", "/usr/local/bin/engram", "engram 1.10", false, "v1.10.1", "1.10", UpdateAvailable},
		{"first version in the output", "/usr/local/bin/engram", "engram 1.2.3 (go 1.22.0)\n", false, "v1.2.3", "1.2.3", UpToDate},
		{"suffix is ignored", "/usr/local/bin/engram", "1.2.3-rc1", false, "v1.2.3", "1.2.3", UpToDate},
		{"dev build", "/usr/local/bin/engram", "engram dev", false, "v1.0.0", "dev", DevBuild},
		{"dev is case-insensitive", "/usr/local/bin/engram", "version: DEV\n", false, "v1.0.0", "dev", DevBuild},
		{"dev wins over a number", "/usr/local/bin/engram", "engram 1.2.3 dev", false, "v1.0.0", "dev", DevBuild},
		{"devel is not dev", "/usr/local/bin/engram", "devel 1.2.3", false, "v1.2.3", "1.2.3", UpToDate},
		{"no version in the output", "/usr/local/bin/engram", "hello", false, "v1.0.0", "", VersionUnknown},
		{"empty output", "/usr/local/bin/engram", "", false, "v1.0.0", "", VersionUnknown},
		{"command fails", "/usr/local/bin/engram", "engram version 1.0.0", true, "v1.0.0", "", VersionUnknown},
		{"not on PATH", "", "", false, "v1.0.0", "", NotInstalled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newContractWorld(t)
			w.installed(tc.path, tc.output)
			w.fail = tc.fail
			w.releases("[" + contractRelease(tc.latest) + "]")
			r := w.checkEngram()
			if r.Status != tc.want || r.InstalledVersion != tc.wantInstalled || r.Err != nil {
				t.Fatalf("result = %+v, want %s installed %q", r, tc.want, tc.wantInstalled)
			}
			if r.LatestVersion != strings.TrimPrefix(tc.latest, "v") || r.ReleaseURL != contractReleasePage+tc.latest || r.UpdateHint != contractEngramHint {
				t.Fatalf("result = %+v", r)
			}
			if tc.path == "" {
				if len(w.calls) != 0 {
					t.Fatalf("a missing tool was still run: %v", w.calls)
				}
				return
			}
			if !reflect.DeepEqual(w.calls, []contractCall{{"engram", []string{"version"}}}) {
				t.Fatalf("detect calls = %v, want one `engram version`", w.calls)
			}
		})
	}
}

func TestContractFallbackPathWhenNotOnPath(t *testing.T) {
	w := newContractWorld(t)
	home, _ := userHomeDir()
	fallback := filepath.Join(home, ".local", "bin", "engram")
	if err := os.MkdirAll(filepath.Dir(fallback), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fallback, []byte("placeholder"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.output = "engram version 1.0.0"
	w.releases("[" + contractRelease("v1.0.0") + "]")
	r := w.checkEngram()
	if r.Status != UpToDate || r.InstalledVersion != "1.0.0" {
		t.Fatalf("result = %+v", r)
	}
	if !reflect.DeepEqual(w.calls, []contractCall{{fallback, []string{"version"}}}) {
		t.Fatalf("detect calls = %v, want the fallback path run directly", w.calls)
	}

	// Found on disk but unusable: still reported as not installed, because PATH does not hold it.
	w.calls, w.output = nil, "garbage"
	if r := w.checkEngram(); r.Status != NotInstalled || r.InstalledVersion != "" {
		t.Fatalf("unusable fallback = %+v", r)
	}
}

func TestContractHomebrewManagedHint(t *testing.T) {
	w := newContractWorld(t)
	w.installed("/x/Cellar/engram/1.0.0/bin/engram", "1.0.0")
	w.releases("[" + contractRelease("v1.1.0") + "]")
	r := w.checkEngram()
	if r.Status != UpdateAvailable || r.UpdateHint != system.HomebrewManagedWarning("engram") || r.UpdateHint == contractEngramHint {
		t.Fatalf("result = %+v", r)
	}
	if got := engramHint(contractProfile); got != r.UpdateHint {
		t.Fatalf("engramHint = %q", got)
	}
	if got := updateHint(ToolInfo{Name: "something-else"}, contractProfile); got != "" {
		t.Fatalf("updateHint(unknown tool) = %q, want empty", got)
	}
}

func TestContractToolWithoutDetectCommandOrTagPattern(t *testing.T) {
	w := newContractWorld(t)
	orig := Tools
	t.Cleanup(func() { Tools = orig })
	Tools = []ToolInfo{
		{Name: "built-in", Owner: "o", Repo: "r"},
		{Name: "bad-pattern", Owner: "o", Repo: "r", ReleaseTagPattern: "("},
		{Name: "blank-pattern", Owner: "o", Repo: "r", ReleaseTagPattern: "  "},
	}
	latest := "https://api.github.com/repos/o/r/releases/latest"
	w.github.replies[latest] = contractReply{status: 200, body: `{"tag_name":"v2.0.0","html_url":"u","prerelease":true}`}

	for _, tc := range []struct {
		build         string
		wantInstalled string
		want          UpdateStatus
	}{
		{"1.0.0", "1.0.0", UpdateAvailable}, {"v2.0.0", "v2.0.0", UpToDate}, {"dev", "dev", DevBuild},
		{"", "", VersionUnknown}, {"unknown", "unknown", VersionUnknown},
	} {
		results := CheckFiltered(context.Background(), tc.build, contractProfile, []string{"built-in"})
		if len(results) != 1 {
			t.Fatalf("results = %+v", results)
		}
		r := results[0]
		// The latest-release endpoint is trusted as is: no draft or prerelease filtering.
		if r.Status != tc.want || r.InstalledVersion != tc.wantInstalled || r.LatestVersion != "2.0.0" || r.ReleaseURL != "u" || r.UpdateHint != "" {
			t.Errorf("build %q: %+v, want %s", tc.build, r, tc.want)
		}
	}
	if len(w.calls) != 0 {
		t.Fatalf("a tool without a detect command ran %v", w.calls)
	}

	all := CheckAll(context.Background(), "1.0.0", contractProfile)
	if len(all) != 3 || all[0].Tool.Name != "built-in" || all[1].Tool.Name != "bad-pattern" || all[2].Tool.Name != "blank-pattern" {
		t.Fatalf("results are not in registry order: %+v", all)
	}
	if all[1].Status != CheckFailed || all[1].Err == nil || !strings.HasPrefix(all[1].Err.Error(), "compile release tag pattern for o/r: ") {
		t.Fatalf("bad pattern = %+v", all[1])
	}
	if all[2].Status != UpdateAvailable {
		t.Fatalf("a blank pattern did not use the latest-release endpoint: %+v", all[2])
	}
	for _, u := range w.github.urls() {
		if u != latest {
			t.Fatalf("unexpected request %s", u)
		}
	}

	w.github.replies[latest] = contractReply{status: 200, body: "nope"}
	r := CheckFiltered(context.Background(), "1.0.0", contractProfile, []string{"built-in"})[0]
	if r.Status != CheckFailed || r.Err == nil || !strings.HasPrefix(r.Err.Error(), "decode github release: ") {
		t.Fatalf("undecodable latest release = %+v", r)
	}
	w.github.replies[latest] = contractReply{status: 404}
	r = CheckFiltered(context.Background(), "1.0.0", contractProfile, []string{"built-in"})[0]
	if r.Err == nil || r.Err.Error() != "no releases found for o/r (HTTP 404)" {
		t.Fatalf("missing latest release = %+v", r)
	}
}

func TestContractVersionHelpers(t *testing.T) {
	for raw, want := range map[string]string{
		"v1.2.3": "1.2.3", " v1.2.3\n": "1.2.3", "1.2": "1.2", "release-1.2.3-beta": "1.2.3",
		"dev": "dev", "": "", "vv1.0.0": "1.0.0", "nightly": "nightly", "1.2.3.4": "1.2.3",
	} {
		if got := normalizeVersion(raw); got != want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", raw, got, want)
		}
	}
	for v, want := range map[string]bool{"1.2.3": true, "1.2": true, "x1.2y": true, "1": false, "dev": false, "": false, "1.": false} {
		if got := isSemver(v); got != want {
			t.Errorf("isSemver(%q) = %v, want %v", v, got, want)
		}
	}
	for v, want := range map[string][3]int{
		"1.2.3": {1, 2, 3}, "1.2": {1, 2, 0}, "7": {7, 0, 0}, "": {0, 0, 0}, "1.x.3": {1, 0, 3}, "1.2.3.4": {1, 2, 0}, "1.2.3-rc": {1, 2, 0},
	} {
		if got := parseVersionParts(v); got != want {
			t.Errorf("parseVersionParts(%q) = %v, want %v", v, got, want)
		}
	}
	for _, tc := range []struct {
		local, remote string
		want          UpdateStatus
	}{
		{"1.0.0", "1.0.0", UpToDate}, {"1.0.0", "1.0.1", UpdateAvailable}, {"1.0.1", "1.0.0", UpToDate},
		{"1.9.9", "1.10.0", UpdateAvailable}, {"2.0.0", "1.99.99", UpToDate}, {"1.2", "1.2.0", UpToDate},
		{"0.9.0", "1.0.0", UpdateAvailable}, {"1.0.0", "", UpToDate},
	} {
		if got := compareVersions(tc.local, tc.remote); got != tc.want {
			t.Errorf("compareVersions(%q, %q) = %q, want %q", tc.local, tc.remote, got, tc.want)
		}
	}
	for out, want := range map[string]string{
		"": "", "engram version 1.2.3": "1.2.3", "dev": "dev", "engram dev": "dev", "Dev build": "dev",
		"developer 3.4": "3.4", "no digits": "", "1": "",
	} {
		if got := parseVersionFromOutput(out); got != want {
			t.Errorf("parseVersionFromOutput(%q) = %q, want %q", out, got, want)
		}
	}
}

func contractStubCheck(calls *int, results []UpdateResult) func(context.Context, string, system.PlatformProfile) []UpdateResult {
	return func(_ context.Context, version string, profile system.PlatformProfile) []UpdateResult {
		*calls++
		if version != "1.2.3" || profile != contractProfile {
			panic("the check function did not receive the caller's version and profile")
		}
		return results
	}
}

func contractSeedLastCheck(t *testing.T, home string, at time.Time) {
	t.Helper()
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, Persona: "keep-me", LastUpdateCheck: &at}); err != nil {
		t.Fatal(err)
	}
}

func TestContractCooldownGate(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	ok := []UpdateResult{{Tool: ToolInfo{Name: "engram"}, Status: UpToDate}}
	for _, tc := range []struct {
		name    string
		last    time.Duration // how long before now the last check ran
		ttl     time.Duration
		skipped bool
	}{
		{"inside the window", time.Hour, 6 * time.Hour, true},
		{"just checked", 0, 6 * time.Hour, true},
		{"one nanosecond inside", 6*time.Hour - time.Nanosecond, 6 * time.Hour, true},
		{"exactly the ttl", 6 * time.Hour, 6 * time.Hour, false},
		{"past the ttl", 7 * time.Hour, 6 * time.Hour, false},
		{"last check in the future", -time.Minute, 6 * time.Hour, false},
		{"zero ttl forces a check", 0, 0, false},
		{"negative ttl forces a check", time.Minute, -time.Hour, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newContractWorld(t)
			home := t.TempDir()
			last := now.Add(-tc.last)
			contractSeedLastCheck(t, home, last)
			before, _ := os.ReadFile(state.Path(home))
			calls := 0
			report := CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, tc.ttl, clock, contractStubCheck(&calls, ok))
			if tc.skipped {
				if report.State != CheckSkipped || report.Results != nil || calls != 0 {
					t.Fatalf("report = %+v after %d calls, want a skip", report, calls)
				}
				if after, _ := os.ReadFile(state.Path(home)); string(after) != string(before) {
					t.Fatal("a skipped check rewrote state.json")
				}
				return
			}
			if report.State != CheckCompleted || !reflect.DeepEqual(report.Results, ok) || calls != 1 {
				t.Fatalf("report = %+v after %d calls, want a completed check", report, calls)
			}
			got, err := state.Read(home)
			if err != nil || got.LastUpdateCheck == nil || !got.LastUpdateCheck.Equal(now) {
				t.Fatalf("LastUpdateCheck = %v, %v; want %v", got.LastUpdateCheck, err, now)
			}
			if got.Persona != "keep-me" || !reflect.DeepEqual(got.InstalledAgents, []string{"claude-code"}) {
				t.Fatalf("other state was lost: %+v", got)
			}
		})
	}
}

func TestContractCooldownPersistence(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	failed := UpdateResult{Tool: ToolInfo{Name: "a"}, Status: CheckFailed, Err: errors.New("x")}
	good := UpdateResult{Tool: ToolInfo{Name: "b"}, Status: UpdateAvailable}

	t.Run("first run creates state", func(t *testing.T) {
		newContractWorld(t)
		home := t.TempDir()
		calls := 0
		report := CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, UpdateCheckTTL, clock, contractStubCheck(&calls, []UpdateResult{good}))
		if report.State != CheckCompleted || calls != 1 {
			t.Fatalf("report = %+v", report)
		}
		got, err := state.Read(home)
		if err != nil || got.LastUpdateCheck == nil || !got.LastUpdateCheck.Equal(now) {
			t.Fatalf("state = %+v, %v", got, err)
		}
		// The next launch inside the window is skipped.
		report = CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, UpdateCheckTTL, clock, contractStubCheck(&calls, []UpdateResult{good}))
		if report.State != CheckSkipped || calls != 1 {
			t.Fatalf("second report = %+v after %d calls", report, calls)
		}
	})
	t.Run("no results still counts as a completed check", func(t *testing.T) {
		newContractWorld(t)
		home := t.TempDir()
		calls := 0
		report := CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, UpdateCheckTTL, clock, contractStubCheck(&calls, nil))
		if report.State != CheckCompleted || report.Results != nil {
			t.Fatalf("report = %+v", report)
		}
		if got, err := state.Read(home); err != nil || got.LastUpdateCheck == nil {
			t.Fatalf("timestamp not recorded: %+v, %v", got, err)
		}
	})
	t.Run("any failed tool keeps the old timestamp", func(t *testing.T) {
		for _, results := range [][]UpdateResult{{failed}, {good, failed}} {
			newContractWorld(t)
			home := t.TempDir()
			old := now.Add(-48 * time.Hour)
			contractSeedLastCheck(t, home, old)
			before, _ := os.ReadFile(state.Path(home))
			calls := 0
			report := CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, UpdateCheckTTL, clock, contractStubCheck(&calls, results))
			if report.State != CheckUnsuccessful || !reflect.DeepEqual(report.Results, results) || calls != 1 {
				t.Fatalf("report = %+v", report)
			}
			if after, _ := os.ReadFile(state.Path(home)); string(after) != string(before) {
				t.Fatal("an unsuccessful check rewrote state.json")
			}
		}
		newContractWorld(t)
		home := t.TempDir()
		calls := 0
		CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, UpdateCheckTTL, clock, contractStubCheck(&calls, []UpdateResult{failed}))
		if _, err := os.Stat(state.Path(home)); !os.IsNotExist(err) {
			t.Fatal("an unsuccessful first check created state.json")
		}
	})
	t.Run("empty home neither reads nor writes state", func(t *testing.T) {
		w := newContractWorld(t)
		home, _ := userHomeDir()
		contractSeedLastCheck(t, home, now)
		before, _ := os.ReadFile(state.Path(home))
		calls := 0
		for i := 0; i < 2; i++ {
			report := CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, "", UpdateCheckTTL, clock, contractStubCheck(&calls, []UpdateResult{good}))
			if report.State != CheckCompleted {
				t.Fatalf("report = %+v", report)
			}
		}
		if after, _ := os.ReadFile(state.Path(home)); calls != 2 || string(after) != string(before) {
			t.Fatalf("calls = %d; the real home's state was consulted or changed", calls)
		}
		_ = w
	})
	t.Run("unreadable state runs the check and is left as found", func(t *testing.T) {
		newContractWorld(t)
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Dir(state.Path(home)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(state.Path(home), []byte("{corrupt"), 0o644); err != nil {
			t.Fatal(err)
		}
		calls := 0
		report := CheckAllWithCooldownReport(context.Background(), "1.2.3", contractProfile, home, UpdateCheckTTL, clock, contractStubCheck(&calls, []UpdateResult{good}))
		if report.State != CheckCompleted || calls != 1 {
			t.Fatalf("report = %+v", report)
		}
		if after, _ := os.ReadFile(state.Path(home)); string(after) != "{corrupt" {
			t.Fatalf("corrupt state was overwritten: %q", after)
		}
	})
}

func TestContractRenderCLI(t *testing.T) {
	tool := func(name string) ToolInfo { return ToolInfo{Name: name} }
	header := "Update Check\n============\n\n"
	for _, tc := range []struct {
		name    string
		results []UpdateResult
		want    string
	}{
		{"no results", nil, header + "\nAll tools are up to date!\n" + contractManualLine},
		{"up to date", []UpdateResult{{Tool: tool("engram"), InstalledVersion: "1.0.0", LatestVersion: "1.0.0", Status: UpToDate, UpdateHint: "unused"}},
			header + "  [ok] engram        installed: 1.0.0       latest: 1.0.0     \n\nAll tools are up to date!\n" + contractManualLine},
		{"update with and without a hint", []UpdateResult{
			{Tool: tool("engram"), InstalledVersion: "1.0.0", LatestVersion: "1.1.0", Status: UpdateAvailable, UpdateHint: "run this"},
			{Tool: tool("other"), InstalledVersion: "2.0.0", LatestVersion: "3.0.0", Status: UpdateAvailable},
		}, header + "  [UP] engram        installed: 1.0.0       latest: 1.1.0       run this\n" +
			"  [UP] other         installed: 2.0.0       latest: 3.0.0     \n\n2 update(s) available.\n" + contractManualLine},
		{"failed with and without an error", []UpdateResult{
			{Tool: tool("engram"), InstalledVersion: "1.0.0", Status: CheckFailed, Err: errors.New("boom")},
			{Tool: tool("other"), Status: CheckFailed},
		}, header + "  [!!] engram        installed: 1.0.0       latest: -           check failed: boom\n" +
			"  [!!] other         installed: -           latest: -           check failed\n\nUpdate check incomplete: 2 tool(s) failed to check.\n" + contractManualLine},
		{"update and failure", []UpdateResult{
			{Tool: tool("a"), InstalledVersion: "1", LatestVersion: "2", Status: UpdateAvailable},
			{Tool: tool("b"), Status: CheckFailed},
		}, header + "  [UP] a             installed: 1           latest: 2         \n" +
			"  [!!] b             installed: -           latest: -           check failed\n\n1 update(s) available. 1 check(s) failed.\n" + contractManualLine},
		{"unknown version alone", []UpdateResult{{Tool: tool("engram"), LatestVersion: "1.0.0", Status: VersionUnknown}},
			header + "  [??] engram        installed: -           latest: 1.0.0     \n\nUpdate state could not be determined for 1 tool(s).\n" + contractManualLine},
		{"unknown next to an update", []UpdateResult{
			{Tool: tool("a"), InstalledVersion: "1", LatestVersion: "2", Status: UpdateAvailable},
			{Tool: tool("b"), LatestVersion: "2", Status: VersionUnknown},
		}, header + "  [UP] a             installed: 1           latest: 2         \n" +
			"  [??] b             installed: -           latest: 2         \n\n1 update(s) available.\nUpdate state could not be determined for 1 tool(s).\n" + contractManualLine},
		{"not installed, dev build and an unknown status count as up to date", []UpdateResult{
			{Tool: tool("a"), LatestVersion: "2", Status: NotInstalled},
			{Tool: tool("b"), InstalledVersion: "dev", LatestVersion: "2", Status: DevBuild},
			{Tool: tool("a-very-long-tool-name"), InstalledVersion: "1.22.333-long", LatestVersion: "2", Status: "mystery"},
		}, header + "  [--] a             installed: -           latest: 2         \n" +
			"  [dev] b             installed: dev         latest: 2         \n" +
			"  [  ] a-very-long-tool-name  installed: 1.22.333-long  latest: 2         \n\nAll tools are up to date!\n" + contractManualLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := RenderCLI(tc.results); got != tc.want {
				t.Fatalf("RenderCLI =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestContractSummaryHelpers(t *testing.T) {
	results := []UpdateResult{
		{Tool: ToolInfo{Name: "a"}, InstalledVersion: "1.0.0", LatestVersion: "1.1.0", Status: UpdateAvailable},
		{Tool: ToolInfo{Name: "b"}, InstalledVersion: "1.0.0", LatestVersion: "1.0.0", Status: UpToDate},
		{Tool: ToolInfo{Name: "c"}, Status: CheckFailed},
		{Tool: ToolInfo{Name: "d"}, InstalledVersion: "", LatestVersion: "2.0.0", Status: UpdateAvailable},
		{Tool: ToolInfo{Name: "e"}, Status: CheckFailed},
	}
	if got := UpdateSummaryLine(results); got != "a 1.0.0 -> 1.1.0, d  -> 2.0.0" {
		t.Errorf("UpdateSummaryLine = %q", got)
	}
	if got := UpdateSummaryLine(results[1:3]); got != "" {
		t.Errorf("UpdateSummaryLine without updates = %q", got)
	}
	if !HasUpdates(results) || HasUpdates(results[1:3]) || HasUpdates(nil) {
		t.Error("HasUpdates is wrong")
	}
	if got := CheckFailures(results); !reflect.DeepEqual(got, []string{"c", "e"}) {
		t.Errorf("CheckFailures = %v", got)
	}
	if got := CheckFailures(nil); got == nil || len(got) != 0 {
		t.Errorf("CheckFailures(nil) = %#v, want an empty non-nil slice", got)
	}
	if !HasCheckFailures(results) || HasCheckFailures(results[:2]) || HasCheckFailures(nil) {
		t.Error("HasCheckFailures is wrong")
	}
}
