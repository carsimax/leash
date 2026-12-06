// Package app decides which lsh command runs and in which order the startup
// checks happen. The commands themselves live in other packages.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mattn/go-isatty"

	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/retired"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// Seams that tests replace.
var (
	ensureCurrentOSSupported = system.EnsureCurrentOSSupported
	detectSystem             = system.Detect
	isattyFn                 = func(fd uintptr) bool {
		return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
	}
)

const (
	errNoTerminal       = "lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for non-interactive use"
	orchestratorUsage   = "usage: lsh orchestrator mode <full-delegation|status> [--json]"
	migrationNoticeText = "lsh: migrated the legacy gentle-ai install (%d paths); run `lsh sync` to refresh managed assets\n"
)

// Run executes the command line of the process. A command that asks for a
// specific exit status ends the process here; any other error is returned for
// the caller to print.
func Run() error {
	err := RunArgs(os.Args[1:], os.Stdout)
	var exit *cli.ExitError
	if errors.As(err, &exit) {
		if exit.Message != "" {
			fmt.Fprintln(os.Stderr, exit.Message)
		}
		os.Exit(exit.Code)
	}
	return err
}

// RunArgs runs one lsh invocation, writing command output to stdout. With no
// arguments it starts the interactive TUI.
func RunArgs(args []string, stdout io.Writer) error {
	if len(args) == 0 && !(isattyFn(os.Stdin.Fd()) && isattyFn(os.Stdout.Fd())) {
		return errors.New(errNoTerminal)
	}

	cli.AppVersion = Version
	upgrade.AppVersion = Version

	if err := migrateLegacyInstall(); err != nil {
		return err
	}

	if len(args) > 0 {
		rest := args[1:]

		// Platform-independent commands: they need neither the isolation
		// variables, the platform gate nor system detection. Tests read the
		// case labels of this switch and the text of its review arm, so only
		// those verbs may appear here and the review routing stays inline.
		switch args[0] {
		case "version", "--version", "-v":
			fmt.Fprintf(stdout, "lsh %s\n", Version)
			return nil
		case "help", "--help", "-h":
			printHelp(stdout, Version)
			return nil
		case "uninstall":
			return runUninstall(rest, stdout)
		case "skill-registry":
			return runSkillRegistry(rest, stdout)
		case "codegraph":
			return cli.RunCodeGraph(rest, stdout)
		case "guard":
			return cli.RunGuard(rest, stdout)
		case "statusline":
			return cli.RunStatusline(rest, stdout)
		case "session":
			return cli.RunSession(rest, stdout)
		case "orchestrator":
			return runOrchestrator(rest, stdout)
		case "review":
			// mode and consent are routed here so both stay reachable when
			// review itself is switched off.
			if len(args) > 1 && args[1] == "mode" {
				return cli.RunReviewMode(args[2:], stdout)
			}
			if len(args) > 1 && args[1] == "consent" {
				return cli.RunReviewConsent(args[2:], stdout)
			}
			return cli.RunReview(rest, stdout)
		case "install":
			if hasHelpFlag(rest) {
				cli.PrintInstallHelp(stdout)
				return nil
			}
		case "sync":
			if hasHelpFlag(rest) {
				cli.PrintSyncHelp(stdout)
				return nil
			}
		case "restore":
			if hasHelpFlag(rest) {
				return cli.RunRestore([]string{"--help"}, stdout)
			}
		}
	}
	return runWithDetection(args, stdout)
}

// migrateLegacyInstall renames an install made under the gentle-ai names. It
// runs on every invocation and its failure stops every command.
func migrateLegacyInstall() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	changed, err := retired.MigrateLegacyPrefix(home)
	if err != nil {
		return fmt.Errorf("migrate legacy gentle-ai install to lsh: %w", err)
	}
	if len(changed) > 0 {
		fmt.Fprintf(os.Stderr, migrationNoticeText, len(changed))
	}
	return nil
}

// runWithDetection validates the environment and the platform, detects the
// system and then dispatches the remaining commands or starts the TUI.
func runWithDetection(args []string, stdout io.Writer) error {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}

	var parsedUpgrade upgradeArgs
	if command == "upgrade" {
		parsed, err := parseUpgradeArgs(args[1:])
		if err != nil {
			return err
		}
		parsedUpgrade = parsed
	}

	if err := validateIsolationEnv(); err != nil {
		return err
	}
	if err := ensureCurrentOSSupported(); err != nil {
		return err
	}

	detection, err := detectSystem(context.Background())
	if err != nil {
		return fmt.Errorf("detect system: %w", err)
	}
	if !detection.System.Supported {
		return system.EnsureSupportedPlatform(detection.System.Profile)
	}

	var prepared cli.PreparedInstall
	if command == "install" {
		prepared, err = cli.PrepareInstall(args[1:], detection)
		if err != nil {
			return err
		}
	}

	if len(args) == 0 {
		return startTUI(detection)
	}

	if command == "update" {
		return runUpdate(context.Background(), Version, cli.ResolveInstallProfile(detection), stdout)
	}
	if command == "upgrade" {
		return runUpgrade(context.Background(), parsedUpgrade, detection, stdout)
	}
	if command == "install" {
		return runInstall(prepared, detection, stdout)
	}
	if command == "sync" {
		return runSync(args[1:], stdout)
	}
	if command == "restore" {
		return cli.RunRestore(args[1:], stdout)
	}
	if command == "doctor" {
		return cli.RunDoctor(context.Background(), stdout)
	}
	return fmt.Errorf("unknown command %q — run 'lsh help' for available commands", command)
}

// runUninstall prints the report whenever a backup was taken, including when
// the uninstall itself failed.
func runUninstall(args []string, stdout io.Writer) error {
	result, err := cli.RunUninstall(args, stdout)
	if result.Manifest.ID != "" {
		fmt.Fprintln(stdout, cli.RenderUninstallReport(result))
	}
	return err
}

func runOrchestrator(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "mode" {
		return errors.New(orchestratorUsage)
	}
	return cli.RunOrchestratorMode(args[1:], stdout)
}

func runInstall(prepared cli.PreparedInstall, detection system.DetectionResult, stdout io.Writer) error {
	result, err := cli.RunPreparedInstall(prepared, detection)
	if err != nil {
		return err
	}
	if result.DryRun {
		fmt.Fprintln(stdout, cli.RenderDryRun(result))
		return nil
	}
	fmt.Fprint(stdout, verify.RenderReport(result.Verify))
	fmt.Fprint(stdout, cli.RenderInstallManualActions(result))
	return nil
}

// runSync prints the report for a complete or a partial sync; a partial sync
// still returns its error so the exit status is not zero.
func runSync(args []string, stdout io.Writer) error {
	result, err := cli.RunSync(args)
	var partial *cli.PartialSyncError
	if err != nil && !errors.As(err, &partial) {
		return err
	}
	fmt.Fprintln(stdout, cli.RenderSyncReport(result))
	return err
}
