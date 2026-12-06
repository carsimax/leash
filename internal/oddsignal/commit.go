package oddsignal

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// SliceLines is the ODD slice size in authored changed lines.
const SliceLines = 400

var (
	generated   = regexp.MustCompile(`(^|/)(pnpm-lock\.yaml|package-lock\.json|yarn\.lock|bun\.lockb?|Cargo\.lock|go\.sum|poetry\.lock|composer\.lock|Gemfile\.lock)$|\.min\.(js|css)$`)
	commitCmd   = regexp.MustCompile(`^\s*(\w+=\S*\s+)*git(\s+-[Cc]\s+\S+)*\s+commit(\s|$)`)
	commitSplit = regexp.MustCompile(`[;&|(\n]`)
	segmentSep  = regexp.MustCompile(`;|&&|\|\||\n`)
	cdSegment   = regexp.MustCompile(`^\s*cd\s+("[^"]+"|'[^']+'|\S+)\s*$`)
	gitDirFlag  = regexp.MustCompile(`\bgit\s+-C\s+("[^"]+"|'[^']+'|\S+)\s+(?:-[Cc]\s+\S+\s+)*commit\b`)
)

// GitFunc runs git in cwd and returns trimmed stdout; false on any failure.
type GitFunc func(cwd string, args ...string) (string, bool)

// IsGitCommitCommand: a git commit that starts a shell segment, not text that mentions one.
func IsGitCommitCommand(command string) bool {
	for _, seg := range commitSplit.Split(command, -1) {
		if commitCmd.MatchString(seg) {
			return true
		}
	}
	return false
}

func unquote(s string) string { return strings.Trim(s, `"'`) }

func resolve(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}

// CommitTargetDirectory: `git -C <dir>` under every `cd <dir>` segment before the commit, else cwd.
func CommitTargetDirectory(command, cwd string) string {
	base := cwd
	for _, seg := range segmentSep.Split(command, -1) {
		if commitCmd.MatchString(seg) {
			break
		}
		if m := cdSegment.FindStringSubmatch(seg); m != nil {
			base = resolve(base, unquote(m[1]))
		}
	}
	if m := gitDirFlag.FindStringSubmatch(command); m != nil {
		return resolve(base, unquote(m[1]))
	}
	return base
}

func runGit(cwd string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func defaultBranch(cwd string, git GitFunc) string {
	if r, ok := git(cwd, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); ok && r != "" {
		return r
	}
	for _, name := range []string{"main", "master"} {
		if _, ok := git(cwd, "rev-parse", "--verify", "-q", "refs/heads/"+name); ok {
			return name
		}
	}
	return ""
}

// CommitSliceReport is one line for the parent after a commit on a feature
// branch, or "" when there is no slice to report. A nil git runs the real one.
func CommitSliceReport(cwd string, git GitFunc) string {
	if git == nil {
		git = runGit
	}
	branch, ok := git(cwd, "symbolic-ref", "-q", "--short", "HEAD")
	if !ok || branch == "" {
		return ""
	}
	target := defaultBranch(cwd, git)
	if target == "" || branch == target || "origin/"+branch == target {
		return ""
	}
	base, ok := git(cwd, "merge-base", "HEAD", target)
	if !ok || base == "" {
		return ""
	}
	cs, _ := git(cwd, "rev-list", "--count", base+"..HEAD")
	commits, err := strconv.Atoi(cs)
	if err != nil || commits <= 0 {
		return ""
	}
	// A failed diff is not an empty one: report nothing rather than 0.
	numstat, ok := git(cwd, "diff", "--numstat", "-z", "-M", base, "HEAD")
	if !ok {
		return ""
	}
	lines := 0
	fields := strings.Split(numstat, "\x00")
	for i := 0; i < len(fields); i++ {
		parts := strings.SplitN(fields[i], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		path := parts[2]
		if path == "" { // a rename leaves the inline path empty, followed by old and new
			if i += 2; i >= len(fields) {
				break
			}
			path = fields[i]
		}
		add, e1 := strconv.Atoi(parts[0])
		del, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || generated.MatchString(path) {
			continue
		}
		lines += add + del
	}
	plural := "s"
	if commits == 1 {
		plural = ""
	}
	head := fmt.Sprintf("Commit slice: %d authored changed lines in %d commit%s on %s since %s (lock files excluded).", lines, commits, plural, branch, target)
	if lines > SliceLines {
		return head + fmt.Sprintf(" Past the ~%d-line slice: note the slice boundary in the feature document and apply the delivery strategy when publishing.", SliceLines)
	}
	return head + fmt.Sprintf(" %d lines left before the ~%d-line slice.", SliceLines-lines, SliceLines)
}
