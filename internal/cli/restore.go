package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

const restoreUsageError = "usage: lsh restore [--list | latest | <id>] [--yes]"

// RestoreFunc writes a backup snapshot back to disk.
type RestoreFunc func(manifest backup.Manifest) error

// RunRestore runs `lsh restore` with the default restore function, reading a
// confirmation from the process stdin.
func RunRestore(args []string, stdout io.Writer) error {
	return runRestore(args, RestoreManagedBackup, stdout, os.Stdin)
}

// RunRestoreWithFn runs `lsh restore` with the given restore function.
func RunRestoreWithFn(args []string, restorer RestoreFunc, stdout io.Writer) error {
	return runRestore(args, restorer, stdout, os.Stdin)
}

// RunRestoreWithFnAndInput runs `lsh restore` with the given restore function,
// reading a confirmation from stdin.
func RunRestoreWithFnAndInput(args []string, restorer RestoreFunc, stdout io.Writer, stdin io.Reader) error {
	return runRestore(args, restorer, stdout, stdin)
}

type restoreOptions struct {
	list    bool
	yes     bool
	targets []string
}

func runRestore(args []string, restorer RestoreFunc, stdout io.Writer, stdin io.Reader) error {
	opts, err := parseRestoreArgs(args)
	if err != nil {
		return writeHelpRequest(err, stdout)
	}
	if len(opts.targets) > 1 {
		return errors.New(restoreUsageError)
	}

	home, err := osUserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	backups := loadBackups(backupRootDir(home))

	if opts.list {
		printBackupList(stdout, backups)
		return nil
	}
	if len(opts.targets) == 0 {
		return errors.New(restoreUsageError)
	}

	manifest, err := resolveRestoreTarget(backups, opts.targets[0])
	if err != nil {
		return err
	}
	if !opts.yes {
		confirmed, err := confirmRestore(stdout, stdin, manifest)
		if err != nil {
			return fmt.Errorf("confirmation: %w", err)
		}
		if !confirmed {
			_, _ = fmt.Fprintln(stdout, "restore cancelled")
			return nil
		}
	}
	if err := restorer(manifest); err != nil {
		return fmt.Errorf("restore failed: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "restore complete — restored backup %s (%s)\n", manifest.ID, manifest.DisplayLabel())
	return nil
}

// newRestoreFlagSet registers the restore flags; -y is an undocumented alias of
// --yes, so the usage lists only -list and -yes.
func newRestoreFlagSet(opts *restoreOptions) *flag.FlagSet {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.BoolVar(&opts.list, "list", false, "list available backups without restoring (--list=false disables listing)")
	fs.BoolVar(&opts.yes, "yes", false, "skip confirmation prompt (--yes=false requires confirmation)")
	fs.BoolVar(&opts.yes, "y", false, "skip confirmation prompt")
	fs.Usage = func() {
		out := fs.Output()
		_, _ = fmt.Fprintf(out, "Usage of restore:\n  lsh restore [--list | latest | <id>] [--yes]\n  -- ends flag parsing; at most one backup target is accepted\n")
		for _, name := range []string{"list", "yes"} {
			f := fs.Lookup(name)
			_, _ = fmt.Fprintf(out, "  -%s\n    \t%s\n", f.Name, f.Usage)
		}
	}
	return fs
}

// parseRestoreArgs examines the arguments one at a time, so flags may come
// before or after the target and a help request is answered wherever it sits
// before "--". A help request is returned as a *helpRequestError.
func parseRestoreArgs(args []string) (*restoreOptions, error) {
	opts := &restoreOptions{}
	fs := newRestoreFlagSet(opts)
	endOfFlags := false
	for _, arg := range args {
		switch {
		case endOfFlags || !strings.HasPrefix(arg, "-"):
			opts.targets = append(opts.targets, arg)
		case arg == "--":
			endOfFlags = true
		default:
			if err := parseCommandFlags(fs, []string{arg}); err != nil {
				var help *helpRequestError
				if errors.As(err, &help) {
					return nil, err
				}
				return nil, fmt.Errorf("parse restore flags: %w", err)
			}
		}
	}
	return opts, nil
}

// backupRootDir is the directory holding one subdirectory per backup.
func backupRootDir(homeDir string) string {
	if os.Getenv(state.HomeEnv) != "" {
		return state.BackupsDir(homeDir)
	}
	return homeDir + "/.lsh/backups"
}

// loadBackups reads every readable manifest directly below root, newest first.
func loadBackups(root string) []backup.Manifest {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var manifests []backup.Manifest
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := backup.ReadManifest(root + "/" + entry.Name() + "/" + backup.ManifestFilename)
		if err != nil {
			continue
		}
		manifests = append(manifests, manifest)
	}
	sort.SliceStable(manifests, func(i, j int) bool {
		return manifests[i].CreatedAt.After(manifests[j].CreatedAt)
	})
	return manifests
}

func printBackupList(stdout io.Writer, backups []backup.Manifest) {
	if len(backups) == 0 {
		_, _ = fmt.Fprintln(stdout, "no backups found")
		return
	}
	_, _ = fmt.Fprintf(stdout, "Available backups (%d):\n", len(backups))
	for i, manifest := range backups {
		line := fmt.Sprintf("  [%d] %s  %s", i+1, manifest.ID, manifest.DisplayLabel())
		if manifest.CreatedByVersion != "" {
			line += fmt.Sprintf("  [v%s]", manifest.CreatedByVersion)
		}
		_, _ = fmt.Fprintln(stdout, line)
	}
}

func resolveRestoreTarget(backups []backup.Manifest, target string) (backup.Manifest, error) {
	if target == "latest" {
		if len(backups) == 0 {
			return backup.Manifest{}, errors.New("no backups available to restore")
		}
		return backups[0], nil
	}
	for _, manifest := range backups {
		if manifest.ID == target {
			return manifest, nil
		}
	}
	return backup.Manifest{}, fmt.Errorf("backup %q not found — use `lsh restore --list` to see available backups", target)
}

func confirmRestore(stdout io.Writer, stdin io.Reader, manifest backup.Manifest) (bool, error) {
	_, _ = fmt.Fprintf(stdout, "Restore backup %s (%s)?\nThis will overwrite your current configuration. Type 'yes' to confirm: ", manifest.ID, manifest.DisplayLabel())
	answer, provided, err := readConfirmationLine(stdin)
	if err != nil {
		return false, fmt.Errorf("read confirmation input: %w", err)
	}
	if !provided {
		return false, errors.New("no confirmation provided (use --yes to skip prompt)")
	}
	return isConfirmation(answer), nil
}

// readConfirmationLine reads one line. provided is false when the input ended
// before any character was read.
func readConfirmationLine(stdin io.Reader) (line string, provided bool, err error) {
	line, err = bufio.NewReader(stdin).ReadString('\n')
	if err == io.EOF {
		return line, line != "", nil
	}
	if err != nil {
		return "", false, err
	}
	return line, true, nil
}

// isConfirmation accepts "yes" in any letter case, surrounded by blanks.
func isConfirmation(answer string) bool {
	return strings.EqualFold(strings.TrimSpace(answer), "yes")
}
