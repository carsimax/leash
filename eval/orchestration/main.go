// Command orchestration-eval measures how Claude Code behaves under the
// installed orchestrator guidance: does it delegate, verify, and at what cost.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const usage = `usage:
  go run . run [--tasks id,...] [--repeat N] [--out DIR] [--config-dir DIR]
               [--tasks-dir DIR] [--timeout 15m] [--permission-mode MODE]
               [--claude-bin PATH] [--keep] [--omit-claude-md]
               [--extra-rule FILE]...
  go run . report DIR [DIR2]
`

func main() { os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr)) }

func realMain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "report":
		return cmdReport(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
	return 2
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tasks := fs.String("tasks", "", "comma-separated task ids (default: all)")
	repeat := fs.Int("repeat", 1, "runs per task")
	out := fs.String("out", "", "output directory (default runs/<timestamp>)")
	cfg := fs.String("config-dir", "", "CLAUDE_CONFIG_DIR for a candidate guidance (default: the installed ~/.claude)")
	tasksDir := fs.String("tasks-dir", "tasks", "directory holding the task corpus")
	timeout := fs.Duration("timeout", 15*time.Minute, "timeout per run")
	perm := fs.String("permission-mode", "bypassPermissions", "claude --permission-mode for the session")
	bin := fs.String("claude-bin", "claude", "claude executable")
	keep := fs.Bool("keep", false, "keep the temporary work dirs")
	omit := fs.Bool("omit-claude-md", false, "inject lsh-*.md agents with omitClaudeMd: true into each work dir (never modifies ~/.claude)")
	var rules ruleList
	fs.Var(&rules, "extra-rule", "copy FILE into <workdir>/.claude/rules/ (repeatable)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *repeat < 1 {
		fmt.Fprintln(stderr, "--repeat must be >= 1")
		return 2
	}
	var ids []string
	if *tasks != "" {
		ids = strings.Split(*tasks, ",")
	}
	list, err := LoadTasks(*tasksDir, ids)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	dir := *out
	if dir == "" {
		dir = filepath.Join("runs", time.Now().Format("20060102-150405"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	opts := RunOptions{ClaudeBin: *bin, ConfigDir: *cfg, PermissionMode: *perm, Timeout: *timeout, Keep: *keep,
		Variant: Variant{OmitClaudeMd: *omit, ExtraRules: rules}}
	if *omit {
		agents, err := UserAgentsDir()
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		opts.AgentsDir = agents
	}
	fmt.Fprintf(stdout, "output: %s (%d task(s) x %d run(s); this spends real tokens)\n", dir, len(list), *repeat)
	fmt.Fprintf(stdout, "variant: %s\n", opts.Variant.Label())
	failed := false
	for _, t := range list {
		for n := 1; n <= *repeat; n++ {
			fmt.Fprintf(stdout, "run %s #%d ... ", t.ID, n)
			res, err := RunOne(t, *tasksDir, dir, n, opts)
			if err != nil {
				fmt.Fprintln(stdout, "error:", err)
				failed = true
				continue
			}
			pass := 0
			for _, e := range res.Expectations {
				if e.Pass {
					pass++
				}
			}
			fmt.Fprintf(stdout, "%d/%d expectations, $%.3f, %ds\n", pass, len(res.Expectations), res.Metrics.CostUSD, res.Metrics.DurationMS/1000)
		}
	}
	fmt.Fprintf(stdout, "report: go run . report %s\n", dir)
	if failed {
		return 1
	}
	return 0
}

func cmdReport(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var stats [][]TaskStats
	var labels []string
	for _, d := range args {
		res, err := LoadResults(d)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		stats = append(stats, Aggregate(res))
		labels = append(labels, ResultsVariant(res))
	}
	if len(stats) == 1 {
		fmt.Fprintf(stdout, "variant: %s\n", labels[0])
	} else {
		fmt.Fprintf(stdout, "base variant: %s\ncand variant: %s\n", labels[0], labels[1])
	}
	if len(stats) == 1 {
		PrintReport(stdout, stats[0])
	} else {
		PrintDiff(stdout, stats[0], stats[1])
	}
	return 0
}
