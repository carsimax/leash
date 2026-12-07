package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
	"github.com/gentleman-programming/gentle-ai/v5/internal/testsupport"
)

// TestMain sandboxes every test of the package, and every child process the
// test binary re-executes, from the developer's machine.
//
// Order matters:
//  1. testenv.Isolate drops XDG_CONFIG_HOME, LSH_HOME and LSH_ENGRAM_BIN.
//  2. LSH_TEST_CLI_STANDIN=1 turns the binary into an `lsh` stand-in that
//     runs one emitted continuation command and exits.
//  3. LSH_CHANNEL is dropped so no install turns into a beta go install.
//  4. GOPATH and GOCACHE are pinned to the real home before HOME moves.
//  5. HOME and USERPROFILE move to a fresh temporary directory.
//  6. The seams that would reach GitHub, npm or a PATH engram are stubbed.
//  7. The tests run, built binaries and the temporary HOME are removed.
//
// It deliberately leaves PATH, GOFLAGS, GITHUB_TOKEN, GH_TOKEN,
// ENGRAM_BASE_URL, LSH_INSTALL_SCOPE and LSH_STATUS_PHASE_TIMINGS alone: tests
// that depend on them set them with t.Setenv. GitHub and npm stay out of reach
// because of the stubs, not because of the environment.
func TestMain(m *testing.M) {
	testenv.Isolate()

	if os.Getenv("LSH_TEST_CLI_STANDIN") == "1" {
		os.Exit(k24RunCLIStandIn(os.Args[1:]))
	}

	k24MustUnsetenv("LSH_CHANNEL")
	pinGoCachesBeforeHomeIsolation()

	home, err := os.MkdirTemp("", "lsh-cli-test-home-*")
	if err != nil {
		panic(fmt.Sprintf("create test HOME: %v", err))
	}
	k24MustSetenv("HOME", home)
	k24MustSetenv("USERPROFILE", home)

	k24StubOutsideWorldSeams()

	code := m.Run()
	testsupport.Cleanup()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// k24RunCLIStandIn plays the `lsh` CLI for a continuation command a parent
// test emitted. It runs against the environment the parent already
// sandboxed, so it moves nothing and stubs only the agent runtime lookup.
// Only `sync` is supported; app.RunArgs cannot be imported here (cycle).
func k24RunCLIStandIn(args []string) int {
	k24MustUnsetenv("LSH_CHANNEL")
	claude.LookPathOverride = k24EveryRuntimePresent

	if len(args) == 0 || args[0] != "sync" {
		fmt.Fprintf(os.Stderr, "stand-in: unsupported CLI arguments %q\n", args)
		return 1
	}
	if _, err := RunSync(args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// pinGoCachesBeforeHomeIsolation fixes GOPATH and GOCACHE to the locations Go
// would derive from the real home, so tests that build the CLI keep a warm
// cache and need no network once HOME points somewhere empty. Explicit values
// win; GOMODCACHE follows GOPATH on its own.
func pinGoCachesBeforeHomeIsolation() {
	if home, err := os.UserHomeDir(); err == nil && os.Getenv("GOPATH") == "" {
		k24MustSetenv("GOPATH", filepath.Join(home, "go"))
	}
	if os.Getenv("GOCACHE") == "" {
		if cache, err := os.UserCacheDir(); err == nil {
			k24MustSetenv("GOCACHE", filepath.Join(cache, "go-build"))
		}
	}
}

// k24StubOutsideWorldSeams replaces the package seams that would download
// Engram, execute a PATH engram, run a community tool installer (npm) or
// depend on which agent runtimes the developer has installed. Tests that need
// the real seam swap it back and restore it in t.Cleanup.
func k24StubOutsideWorldSeams() {
	engramDownloadFn = func(system.PlatformProfile) (string, error) {
		return "", errors.New("engram download not available in tests")
	}
	verifyEngramVersion = func() (string, error) {
		return "", errors.New("engram version not available in tests")
	}
	probeEngramProtocolFlag = func(context.Context) (string, error) {
		return "", errors.New("engram setup --help not available in tests")
	}
	installCommunityToolWithHome = func(id model.CommunityToolID, _ string, homeDir string, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error) {
		return k24GuidanceOnlyCommunityTool(id, homeDir)
	}
	installCommunityToolWithOptions = func(id model.CommunityToolID, _ string, options communitytool.InstallOptions, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error) {
		return k24GuidanceOnlyCommunityTool(id, options.HomeDir)
	}
	claude.LookPathOverride = k24EveryRuntimePresent
}

// k24GuidanceOnlyCommunityTool injects the codegraph guidance the selection
// asks for without running the tool's real installer.
func k24GuidanceOnlyCommunityTool(id model.CommunityToolID, homeDir string) (communitytool.Result, error) {
	_, err := communitytool.InjectCodeGraphGuidanceIfSelected(homeDir, []model.CommunityToolID{id})
	return communitytool.Result{Tool: id}, err
}

// k24EveryRuntimePresent reports every agent runtime as installed.
func k24EveryRuntimePresent(name string) (string, error) {
	return "/usr/local/bin/" + name, nil
}

func k24MustSetenv(key, value string) {
	if err := os.Setenv(key, value); err != nil {
		panic(fmt.Sprintf("set %s: %v", key, err))
	}
}

func k24MustUnsetenv(key string) {
	if err := os.Unsetenv(key); err != nil {
		panic(fmt.Sprintf("unset %s: %v", key, err))
	}
}
