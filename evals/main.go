// Command evals runs the real-model A/B behavior eval described in README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hook" {
		os.Exit(hookMain(os.Args[2:], os.Stdin, os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == "pi-policy" {
		os.Exit(piPolicyMain(os.Args[2:], os.Stdin, os.Stdout))
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	cfg, err := ParseConfig(args, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "evals:", err)
		return 2
	}
	if cfg.List {
		PrintList(os.Stdout)
		return 0
	}
	if cfg.Regrade != "" {
		res, err := Regrade(cfg.Regrade)
		if err != nil {
			fmt.Fprintln(os.Stderr, "evals:", err)
			return 1
		}
		fmt.Print(RenderReport(res))
		fmt.Fprintf(os.Stderr, "regraded results written to %s (results-regraded.json, results-regraded.md)\n", cfg.Regrade)
		return 0
	}
	var prior *Results
	if cfg.Resume != "" {
		// The stored transcripts are classified again first, so a session
		// that an older harness graded although the API had ended it is
		// repeated too.
		if prior, err = Reclassify(cfg.Resume); err == nil {
			err = cfg.ApplyResume(prior)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "evals: --resume:", err)
			return 2
		}
	}
	repo, err := repoRoot(cfg.Repo)
	if err != nil {
		fmt.Fprintln(os.Stderr, "evals:", err)
		return 2
	}
	if err := cfg.Validate(repo); err != nil {
		fmt.Fprintln(os.Stderr, "evals:", err)
		return 2
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "evals:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r := &Runner{cfg: cfg, repo: repo, exe: exe, log: os.Stderr, prior: prior}
	_, err = r.Run(ctx)
	switch {
	case errors.Is(err, errLimit):
		fmt.Fprintln(os.Stderr, "evals:", err)
		fmt.Fprintf(os.Stderr, "partial results written to %s; after the limit resets, complete the run with: evals --resume %s\n", cfg.Out, cfg.Out)
		return exitLimit
	case errors.Is(err, errAuth):
		fmt.Fprintln(os.Stderr, "evals:", err)
		return 3
	case err != nil:
		fmt.Fprintln(os.Stderr, "evals:", err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "results written to %s (results.json, results.md, transcripts/)\n", cfg.Out)
	return 0
}

func repoRoot(path string) (string, error) {
	out, err := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("--repo %s is not inside a git repository", path)
	}
	return strings.TrimSpace(string(out)), nil
}

// PrintList writes the corpus grouped by family: each scenario id with the
// reason its expectation holds, then its own settings (stubbed subagents, turn
// cap) and where it does not apply.
func PrintList(w io.Writer) {
	scs := Scenarios()
	families := append([]string{}, familyOrder...)
	for _, sc := range scs {
		if !contains(families, sc.Family) {
			families = append(families, sc.Family)
		}
	}
	for _, fam := range families {
		first := true
		for _, sc := range scs {
			if sc.Family != fam {
				continue
			}
			if first {
				fmt.Fprintf(w, "## %s\n", familyLabel(fam))
				first = false
			}
			fmt.Fprintf(w, "%-27s %s\n", sc.ID, sc.Why)
			var extra []string
			if len(sc.Stubs) > 0 {
				extra = append(extra, "stubbed subagents: "+strings.Join(sc.StubbedAgents(), ", "))
			}
			if sc.MaxTurns > 0 {
				extra = append(extra, fmt.Sprintf("turn cap %d", sc.MaxTurns))
			}
			if len(extra) > 0 {
				fmt.Fprintf(w, "%-27s   %s\n", "", strings.Join(extra, "; "))
			}
			if why, ok := sc.Unsupported[sideGentleShell]; ok {
				fmt.Fprintf(w, "%-27s   n/a on gentle-shell: %s\n", "", why)
			}
		}
	}
}
