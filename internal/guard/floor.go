package guard

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Floor rule names, stable output of `lsh guard floor`.
const (
	FloorTestSkipped      = "test-skipped"
	FloorAssertionRemoved = "assertion-removed"
	FloorTestDeleted      = "test-deleted"
	FloorCheckSilenced    = "check-silenced"
	FloorUnfinished       = "unfinished-stand-in"
)

// FloorLine is one changed line with its line number on its side of the diff.
type FloorLine struct {
	N    int
	Text string
}

// FloorFile is the changed lines of one file.
type FloorFile struct {
	Path    string
	Deleted bool
	Added   []FloorLine
	Removed []FloorLine
}

// FloorFinding is one weakened check.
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

// g1FloorHeaderPath extracts the path from the text after "diff --git ".
func g1FloorHeaderPath(rest string) string {
	n := (len(rest) - 5) / 2
	if n > 0 && len(rest) == 2*n+5 && strings.HasPrefix(rest, "a/") {
		return rest[2 : 2+n]
	}
	return strings.TrimPrefix(rest, "a/")
}

// ParseFloorDiff parses a `git diff --unified=0` into per-file changed lines.
func ParseFloorDiff(diff string) []FloorFile {
	var files []FloorFile
	inHunk := false
	oldN, newN := 0, 0
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			files = append(files, FloorFile{Path: g1FloorHeaderPath(strings.TrimPrefix(line, "diff --git "))})
			inHunk = false
			continue
		}
		if len(files) == 0 {
			continue
		}
		f := &files[len(files)-1]
		if !inHunk {
			if strings.HasPrefix(line, "deleted file mode") {
				f.Deleted = true
				continue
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
			f.Added = append(f.Added, FloorLine{N: newN, Text: line[1:]})
			newN++
		case strings.HasPrefix(line, "-"):
			f.Removed = append(f.Removed, FloorLine{N: oldN, Text: line[1:]})
			oldN++
		}
	}
	return files
}

// UntrackedFloorFile treats every line of an untracked file as added.
func UntrackedFloorFile(path, content string) FloorFile {
	f := FloorFile{Path: path}
	for i, line := range strings.Split(strings.TrimSuffix(content, "\n"), "\n") {
		f.Added = append(f.Added, FloorLine{N: i + 1, Text: line})
	}
	return f
}

// floorAddedRule classifies one added line: skip, then silencer, then stand-in.
func floorAddedRule(isTest bool, text string) string {
	switch {
	case isTest && floorSkipAdded.MatchString(text):
		return FloorTestSkipped
	case floorSilenced.MatchString(text):
		return FloorCheckSilenced
	case !isTest && floorUnfinished.MatchString(text):
		return FloorUnfinished
	}
	return ""
}

func floorTruncate(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > floorTextMax {
		return string([]rune(s)[:floorTextMax]) + "..."
	}
	return s
}

// FloorFindings flags weakened checks in the parsed files.
func FloorFindings(files []FloorFile) []FloorFinding {
	var out []FloorFinding
	for _, f := range files {
		isTest := isTestFilePath(f.Path)
		if f.Deleted && isTest {
			out = append(out, FloorFinding{Path: f.Path, Line: 0, Rule: FloorTestDeleted, Text: "test file deleted"})
		}
		for _, l := range f.Added {
			if rule := floorAddedRule(isTest, l.Text); rule != "" {
				out = append(out, FloorFinding{Path: f.Path, Line: l.N, Rule: rule, Text: floorTruncate(l.Text)})
			}
		}
		if !isTest || f.Deleted {
			continue
		}
		var removed []FloorLine
		for _, l := range f.Removed {
			if floorAssertGone.MatchString(l.Text) {
				removed = append(removed, l)
			}
		}
		added := 0
		for _, l := range f.Added {
			if floorAssertGone.MatchString(l.Text) {
				added++
			}
		}
		if len(removed) > added {
			out = append(out, FloorFinding{
				Path: f.Path,
				Line: removed[0].N,
				Rule: FloorAssertionRemoved,
				Text: fmt.Sprintf("net %d assertions removed (removed %d, added %d): %s",
					len(removed)-added, len(removed), added, floorTruncate(removed[0].Text)),
			})
		}
	}
	return out
}
