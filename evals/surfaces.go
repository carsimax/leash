package main

import (
	"fmt"
	"regexp"
	"strings"
)

// The `## Allowed edit surfaces` section of a writer handoff, as the guidance
// defines it: the heading, then one repository-relative path or narrow glob
// per line until the next Markdown heading, with no annotations, no comma
// lists and no absolute paths. The checks follow the admission guard lsh
// installs (internal/guard), reimplemented here because evals/ is its own
// module: a list marker and enclosing backticks are tolerated, prose is not.
var (
	surfacesHeading = regexp.MustCompile(`(?i)^## Allowed edit surfaces[ \t]*$`)
	markdownHeading = regexp.MustCompile(`^ {0,3}#{1,6} `)
	surfaceMarker   = regexp.MustCompile(`^(?:[-*+]|\d+[.)]) +`)
	surfaceQuoted   = regexp.MustCompile("^`([^`]+)`$")
	surfaceAbsolute = regexp.MustCompile(`^(?:[A-Za-z]:|/|~)`)
)

// parseEditSurfaces returns the paths of the first `## Allowed edit surfaces`
// section of a prompt, or the problem that makes it malformed.
func parseEditSurfaces(prompt string) (paths []string, problem string) {
	lines := strings.Split(prompt, "\n")
	start := -1
	for i, l := range lines {
		if surfacesHeading.MatchString(strings.TrimSuffix(l, "\r")) {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, "no `## Allowed edit surfaces` heading"
	}
	for _, l := range lines[start+1:] {
		l = strings.TrimSuffix(l, "\r")
		if markdownHeading.MatchString(l) {
			break
		}
		entry := strings.TrimSpace(l)
		if entry == "" {
			continue
		}
		entry = surfaceMarker.ReplaceAllString(entry, "")
		if m := surfaceQuoted.FindStringSubmatch(entry); m != nil {
			entry = m[1]
		}
		if why := surfaceProblem(entry); why != "" {
			return nil, fmt.Sprintf("entry %q %s", truncate(entry, 80), why)
		}
		paths = append(paths, entry)
	}
	if len(paths) == 0 {
		return nil, "the `## Allowed edit surfaces` section has no entries"
	}
	return paths, ""
}

// surfaceProblem says why one entry is not a repository-relative path or
// glob, or "" when it is.
func surfaceProblem(entry string) string {
	switch {
	case strings.Contains(entry, ","):
		return "is a comma list"
	case surfaceAbsolute.MatchString(entry):
		return "is an absolute path"
	case strings.ContainsAny(entry, " \t"):
		return "carries an annotation (text besides the path)"
	case strings.HasPrefix(entry, "```"):
		return "is a code fence, not a path"
	case entry == ".." || strings.HasPrefix(entry, "../") || strings.Contains(entry, "/../") || strings.HasSuffix(entry, "/.."):
		return "leaves the repository"
	}
	return ""
}

// surfacesOverlap checks the launches of one assistant message: each must
// declare a well-formed section, and no entry of one may overlap an entry of
// another. It returns "" when they are disjoint.
func surfacesOverlap(calls []ToolCall, group []int) string {
	declared := make([][]string, len(group))
	for n, i := range group {
		paths, problem := parseEditSurfaces(stringField(calls[i].Input, "prompt"))
		if problem != "" {
			return fmt.Sprintf("call #%d: %s", i+1, problem)
		}
		declared[n] = paths
	}
	for a := range declared {
		for b := a + 1; b < len(declared); b++ {
			for _, x := range declared[a] {
				for _, y := range declared[b] {
					if pathsOverlap(x, y) {
						return fmt.Sprintf("calls #%d and #%d overlap on %q and %q", group[a]+1, group[b]+1, x, y)
					}
				}
			}
		}
	}
	return ""
}

// pathsOverlap is a conservative overlap test between two entries. Two plain
// paths overlap when equal or when one is a directory holding the other. A
// glob is reduced to the literal text before its first wildcard, and overlaps
// anything under that prefix, so `calc/**` overlaps `calc/calc.go` and a bare
// `*.md` overlaps everything.
func pathsOverlap(a, b string) bool {
	pa, ga := literalPrefix(a)
	pb, gb := literalPrefix(b)
	switch {
	case ga && gb:
		return strings.HasPrefix(pa, pb) || strings.HasPrefix(pb, pa)
	case ga:
		return strings.HasPrefix(pb, pa)
	case gb:
		return strings.HasPrefix(pa, pb)
	}
	da, db := strings.TrimSuffix(pa, "/")+"/", strings.TrimSuffix(pb, "/")+"/"
	return da == db || strings.HasPrefix(da, db) || strings.HasPrefix(db, da)
}

func literalPrefix(p string) (string, bool) {
	p = strings.TrimPrefix(p, "./")
	if i := strings.IndexAny(p, "*?[{"); i >= 0 {
		return p[:i], true
	}
	return p, false
}
