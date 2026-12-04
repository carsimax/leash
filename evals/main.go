// Command evals runs the real-model A/B behavior eval described in README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
		for _, sc := range Scenarios() {
			fmt.Printf("%-26s %s\n", sc.ID, sc.Why)
			if why, ok := sc.Unsupported[sideGentleShell]; ok {
				fmt.Printf("%-26s   n/a on gentle-shell: %s\n", "", why)
			}
		}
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
	r := &Runner{cfg: cfg, repo: repo, exe: exe, log: os.Stderr}
	_, err = r.Run(ctx)
	switch {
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
