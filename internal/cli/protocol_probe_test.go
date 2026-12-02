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

// TestMain overrides verifyEngramVersion and probeEngramProtocolFlag with
// hermetic fakes for the whole internal/cli test binary, so pre-existing
// tests never depend on a real installed engram binary being present (or
// absent) on the machine running `go test`. Individual tests that need to
// exercise the new Decision 1 version-gate / Decision 4 probe behavior
// override these vars locally (save/restore), the same pattern already used
// for cmdLookPath elsewhere in this package.
//
// Defaults intentionally mirror "engram not verifiable": empty version
// (falls back to the full protocol section, matching pre-change behavior)
// and an unsupported --protocol flag (omit it, matching pre-change setup
// invocations exactly — see the exact-argv assertions in
// run_integration_test.go).
//
// It does the same for claude/qwen/kilocode/openclaw's own
// LookPathOverride: since gentle-ai now refuses instead of installing a
// missing agent runtime (agentInstallStep in run.go), the many tests in this
// package whose real target is protocol forwarding, engram provisioning,
// workspace resolution, or config injection — not install/detection
// behavior — used to pass only because those binaries happened to be on the
// developer's PATH (openclaw is genuinely on this repo's dev machines, which
// is exactly the kind of accidental dependency this guards against).
// Defaulting them to "present" here makes that accidental dependency an
// intentional, hermetic one; tests that must exercise a genuine absence (the
// refusal itself) override the relevant package's LookPathOverride back to
// missing locally, the same save/restore pattern as everywhere else — see
// e.g. TestRunInstallRefusesMissingKimiRegardlessOfUVPresence for that
// opposite, deliberately-kept case.
func TestMain(m *testing.M) {
	// Neutralize ambient runtime-dir overrides (XDG_CONFIG_HOME) before
	// anything else, including before the stand-in re-exec branch below: a
	// developer shell exporting them would otherwise redirect these tests into
	// real configuration regardless of the sandboxed HOME set up below.
	testenv.Isolate()
	// Subprocess stand-in (#4434 regression): re-executed with the CLI
	// arguments of an emitted continuation command, this test binary must
	// run the real CLI dispatch (flag parsing, agent selection, sync
	// execution), not the test harness below -- which would swap HOME out
	// from under the captured environment the continuation was emitted
	// against. The same LookPath stubs as the harness keep agent discovery
	// hermetic.
	if os.Getenv("GENTLE_AI_TEST_CLI_STANDIN") == "1" {
		if err := os.Unsetenv("GENTLE_AI_CHANNEL"); err != nil {
			panic(err)
		}
		agentPresent := func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
		claude.LookPathOverride = agentPresent
		// The same routing app.RunArgs performs for the sync subcommand
		// (internal/app/app.go: cli.RunSync(args[1:]) -- it cannot be imported
		// here without an import cycle): strip the verb, reject anything else,
		// and run the real flag parsing and sync execution.
		args := os.Args[1:]
		var err error
		switch {
		case len(args) > 0 && args[0] == "sync":
			_, err = RunSync(args[1:])
		default:
			fmt.Fprintf(os.Stderr, "stand-in: unsupported CLI arguments %q\n", args)
			os.Exit(1)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if err := os.Unsetenv("GENTLE_AI_CHANNEL"); err != nil {
		panic(err)
	}
	// Go derives its module and build caches from HOME. Pin them to the
	// developer's existing caches before HOME moves, so tests that build the
	// real CLI (TestCursorJudgmentDayCLISmoke) never need the network.
	pinGoCachesBeforeHomeIsolation()
	testHome, err := os.MkdirTemp("", "gentle-ai-cli-test-home-*")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", testHome); err != nil {
		panic(err)
	}
	if err := os.Setenv("USERPROFILE", testHome); err != nil {
		panic(err)
	}

	// Never reach GitHub from a test: tests that exercise the download path
	// replace this stub.
	engramDownloadFn = func(system.PlatformProfile) (string, error) {
		return "", errors.New("engram download not available in tests")
	}
	verifyEngramVersion = func() (string, error) {
		return "", errors.New("engram version not available in tests")
	}
	probeEngramProtocolFlag = func(context.Context) (string, error) {
		return "", errors.New("engram setup --help not available in tests")
	}

	// Every install selects codegraph by default. Never run its real installer
	// from a test: write only its managed guidance, as a successful install
	// would. Tests that exercise the installer replace these stubs.
	stubCodeGraph := func(id model.CommunityToolID, homeDir string) (communitytool.Result, error) {
		_, err := communitytool.InjectCodeGraphGuidanceIfSelected(homeDir, []model.CommunityToolID{id})
		return communitytool.Result{Tool: id}, err
	}
	installCommunityToolWithHome = func(id model.CommunityToolID, _, homeDir string, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error) {
		return stubCodeGraph(id, homeDir)
	}
	installCommunityToolWithOptions = func(id model.CommunityToolID, _ string, options communitytool.InstallOptions, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error) {
		return stubCodeGraph(id, options.HomeDir)
	}

	agentPresent := func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
	claude.LookPathOverride = agentPresent

	code := m.Run()
	testsupport.Cleanup()
	_ = os.RemoveAll(testHome)
	os.Exit(code)
}

// pinGoCachesBeforeHomeIsolation keeps explicit GOPATH/GOMODCACHE/GOCACHE
// values and otherwise records Go's HOME-derived defaults as explicit values,
// so swapping HOME for a temporary directory does not empty the caches.
func pinGoCachesBeforeHomeIsolation() {
	if home, err := os.UserHomeDir(); err == nil && os.Getenv("GOPATH") == "" {
		if err := os.Setenv("GOPATH", filepath.Join(home, "go")); err != nil {
			panic(err)
		}
	}
	if os.Getenv("GOCACHE") == "" {
		if cache, err := os.UserCacheDir(); err == nil {
			if err := os.Setenv("GOCACHE", filepath.Join(cache, "go-build")); err != nil {
				panic(err)
			}
		}
	}
}
