package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/skillregistry"
)

const skillRegistryUsage = "usage: lsh skill-registry <refresh|list> [flags]"

func runSkillRegistry(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(skillRegistryUsage)
	}
	switch args[0] {
	case "refresh":
		return runSkillRegistryRefresh(args[1:], stdout)
	case "list":
		return runSkillRegistryList(args[1:], stdout)
	}
	return fmt.Errorf("unknown skill-registry command %q (want refresh or list)", args[0])
}

// runSkillRegistryRefresh regenerates the project's skill registry, or skips
// when the working directory is not a project root.
func runSkillRegistryRefresh(args []string, stdout io.Writer) error {
	var force, quiet, noGitignore bool
	cwdFlag := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--force", "-f":
			force = true
		case "--quiet", "-q":
			quiet = true
		case "--no-gitignore":
			noGitignore = true
		case "--cwd":
			if i+1 >= len(args) {
				return errors.New(errCwdNeedsValue)
			}
			i++
			cwdFlag = args[i]
		default:
			return fmt.Errorf("unknown skill-registry refresh argument %q", args[i])
		}
	}

	cwd, home, err := skillRegistryDirs(cwdFlag)
	if err != nil {
		return err
	}

	if reason := skillregistry.RefreshSkip(cwd, home); reason != skillregistry.SkipNone {
		if !quiet {
			fmt.Fprintf(stdout, "Skill registry refresh skipped (%s): %s is not a project root; run it from a project directory (one containing .git or .atl), or create the project first.\n", reason, cwd)
		}
		return nil
	}
	if !noGitignore {
		if err := skillregistry.EnsureATLIgnored(cwd); err != nil {
			return err
		}
	}
	result, err := skillregistry.Regenerate(cwd, home, force)
	if err != nil {
		return err
	}
	if quiet {
		return nil
	}
	if result.Regenerated {
		fmt.Fprintf(stdout, "Skill registry refreshed (%d skills): %s\n", result.SkillCount, result.Registry)
	} else {
		fmt.Fprintf(stdout, "Skill registry up to date (%s): %s\n", result.Reason, result.Registry)
	}
	return nil
}

// skillListing is one element of `skill-registry list --json`.
type skillListing struct {
	Name        string `json:"name"`
	Scope       string `json:"scope"`
	Description string `json:"description"`
	Path        string `json:"path"`
}

// runSkillRegistryList prints the skills a refresh would index. It never
// writes a file.
func runSkillRegistryList(args []string, stdout io.Writer) error {
	asJSON := false
	cwdFlag := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--cwd":
			if i+1 >= len(args) {
				return errors.New(errCwdNeedsValue)
			}
			i++
			cwdFlag = args[i]
		default:
			return fmt.Errorf("unknown skill-registry list argument %q", args[i])
		}
	}

	cwd, home, err := skillRegistryDirs(cwdFlag)
	if err != nil {
		return err
	}

	entries := skillregistry.List(cwd, home)
	listings := make([]skillListing, 0, len(entries))
	for _, entry := range entries {
		listings = append(listings, skillListing{
			Name:        entry.Name,
			Scope:       skillregistry.ScopeForPath(cwd, entry.Path),
			Description: entry.Description,
			Path:        entry.Path,
		})
	}

	if asJSON {
		encoded, err := json.MarshalIndent(listings, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return nil
	}
	if len(listings) == 0 {
		fmt.Fprintln(stdout, "No skills found.")
		return nil
	}
	for _, listing := range listings {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", listing.Name, listing.Scope, listing.Path)
	}
	return nil
}

const errCwdNeedsValue = "--cwd requires a value"

// skillRegistryDirs resolves the absolute project directory (the --cwd value,
// or the process working directory) and the user's home directory.
func skillRegistryDirs(cwdFlag string) (cwd, home string, err error) {
	cwd = cwdFlag
	if cwd == "" {
		if cwd, err = os.Getwd(); err != nil {
			return "", "", fmt.Errorf("resolve cwd: %w", err)
		}
	}
	if cwd, err = filepath.Abs(cwd); err != nil {
		return "", "", fmt.Errorf("resolve cwd: %w", err)
	}
	if home, err = os.UserHomeDir(); err != nil {
		return "", "", fmt.Errorf("resolve home directory: %w", err)
	}
	return cwd, home, nil
}
