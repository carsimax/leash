package guard

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Floor guard: detects checks weakened to turn red into green. The functions
// here are pure over a parsed diff; collecting the diff is the caller's job.

// Floor rule names, stable because they appear in the command output.
const (
	FloorTestSkipped      = "test-skipped"
	FloorAssertionRemoved = "assertion-removed"
	FloorTestDeleted      = "test-deleted"
	FloorCheckSilenced    = "check-silenced"
	FloorUnfinished       = "unfinished-stand-in"
)

// FloorLine is one added or removed line with its line number (new file for
// added lines, base file for removed lines).
type FloorLine struct {
	N    int
	Text string
}

// FloorFile is the change to one path.
type FloorFile struct {
	Path    string
	Deleted bool
	Added   []FloorLine
	Removed []FloorLine
}

// FloorFinding is one weakened-check signal.
type FloorFinding struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Rule string `json:"rule"`
	Text string `json:"text"`
}

const floorTextMax = 160

var (
	floorSkipAdded  = regexp.MustCompile(`\bt\.Skip(f|Now)?\(|\.skip\(|\bxit\(|\bxdescribe\(|\bxtest\(|pytest\.mark\.skip`)
	floorSilenced   = regexp.MustCompile(`//\s*nolint|@ts-ignore|@ts-expect-error|eslint-disable|istanbul ignore|#\s*type:\s*ignore|#\s*noqa`)
	floorAssertGone = regexp.MustCompile(`^\s*t\.(Error|Fatal|Errorf|Fatalf)\(`)
	floorUnfinished = regexp.MustCompile(`panic\(\s*"not implemented"\s*\)|\b(TODO|FIXME)\b`)
	floorHunk       = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
)

// ParseFloorDiff parses `git diff --no-color --unified=0 --no-renames` output.
func ParseFloorDiff(diff string) []FloorFile {
	var files []FloorFile
	var cur *FloorFile
	oldN, newN := 0, 0
	inHunk := false
	for _, line := range strings.Split(diff, "\n") {
		if rest, ok := strings.CutPrefix(line, "diff --git "); ok {
			files = append(files, FloorFile{Path: floorHeaderPath(rest)})
			cur = &files[len(files)-1]
			inHunk = false
			continue
		}
		if cur == nil {
			continue
		}
		if !inHunk {
			if strings.HasPrefix(line, "deleted file mode") {
				cur.Deleted = true
			}
			if m := floorHunk.FindStringSubmatch(line); m != nil {
				oldN, _ = strconv.Atoi(m[1])
				newN, _ = strconv.Atoi(m[2])
				inHunk = true
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "@@"):
			if m := floorHunk.FindStringSubmatch(line); m != nil {
				oldN, _ = strconv.Atoi(m[1])
				newN, _ = strconv.Atoi(m[2])
			}
		case strings.HasPrefix(line, "+"):
			cur.Added = append(cur.Added, FloorLine{N: newN, Text: line[1:]})
			newN++
		case strings.HasPrefix(line, "-"):
			cur.Removed = append(cur.Removed, FloorLine{N: oldN, Text: line[1:]})
			oldN++
		}
	}
	return files
}

// floorHeaderPath extracts P from `a/P b/P` (no renames, so both sides match).
func floorHeaderPath(rest string) string {
	if n := (len(rest) - len("a/ b/")) / 2; n > 0 && len(rest) == 2*n+len("a/ b/") && rest[:2] == "a/" {
		return rest[2 : 2+n]
	}
	return strings.TrimPrefix(rest, "a/")
}

// UntrackedFloorFile treats the whole content of an untracked file as added lines.
func UntrackedFloorFile(path, content string) FloorFile {
	f := FloorFile{Path: path}
	for i, l := range strings.Split(strings.TrimSuffix(content, "\n"), "\n") {
		f.Added = append(f.Added, FloorLine{N: i + 1, Text: l})
	}
	return f
}

// FloorFindings applies the weakened-check rules to the changed files.
func FloorFindings(files []FloorFile) []FloorFinding {
	var out []FloorFinding
	for _, f := range files {
		isTest := isTestFilePath(f.Path)
		if f.Deleted && isTest {
			out = append(out, FloorFinding{Path: f.Path, Rule: FloorTestDeleted, Text: "test file deleted"})
		}
		for _, l := range f.Added {
			if rule := floorAddedRule(isTest, l.Text); rule != "" {
				out = append(out, FloorFinding{Path: f.Path, Line: l.N, Rule: rule, Text: floorTruncate(l.Text)})
			}
		}
		if isTest && !f.Deleted {
			if fd, ok := floorNetAssertionLoss(f); ok {
				out = append(out, fd)
			}
		}
	}
	return out
}

// floorNetAssertionLoss reports one finding per test file whose removed
// assertion lines outnumber its added ones; an assertion edited in place
// (one removed, one added) is not a loss. The finding points at the first
// removed assertion (base line number) and states the net count.
func floorNetAssertionLoss(f FloorFile) (FloorFinding, bool) {
	var first *FloorLine
	removed, added := 0, 0
	for i, l := range f.Removed {
		if floorAssertGone.MatchString(l.Text) {
			if first == nil {
				first = &f.Removed[i]
			}
			removed++
		}
	}
	for _, l := range f.Added {
		if floorAssertGone.MatchString(l.Text) {
			added++
		}
	}
	if removed <= added {
		return FloorFinding{}, false
	}
	return FloorFinding{Path: f.Path, Line: first.N, Rule: FloorAssertionRemoved,
		Text: fmt.Sprintf("net %d assertions removed (removed %d, added %d): %s", removed-added, removed, added, floorTruncate(first.Text))}, true
}

func floorAddedRule(isTest bool, text string) string {
	if isTest && floorSkipAdded.MatchString(text) {
		return FloorTestSkipped
	}
	if floorSilenced.MatchString(text) {
		return FloorCheckSilenced
	}
	if !isTest && floorUnfinished.MatchString(text) {
		return FloorUnfinished
	}
	return ""
}

func floorTruncate(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= floorTextMax {
		return s
	}
	return string([]rune(s)[:floorTextMax]) + "..."
}
