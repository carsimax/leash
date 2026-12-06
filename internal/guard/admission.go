package guard

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"

	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Subagent admission, ported from gentle-shell lib/bounded-writer-admission.ts
// and lib/verifier-admission.ts. A launch is the Claude Code Agent tool (named
// Task before 2.1.63) with subagent_type and prompt in its input.

// WRITER_EDIT_SURFACE_REJECTION closes every writer rejection, after the specific problem.
const WRITER_EDIT_SURFACE_REJECTION = "Fix only that section, then relaunch with the rest of the task unchanged, never shortened or re-summarized; derive the surfaces from the task (narrow repository-relative paths or globs, one per line, until the next Markdown heading) and do not ask the user to write paths or globs. Valid section: `## Allowed edit surfaces` then the lines `internal/cli/**` and `README.md`, nothing else on those lines (no annotations, comma lists or absolute paths), notes under another heading."

// VERIFIER_RISK_REJECTION is the verifier rejection text.
const VERIFIER_RISK_REJECTION = "An independent verifier runs only for a change that declares a named high-risk item (`Risk: item N` from the high-risk list), or once at the end of a multi-unit feature, with a Spec line naming a task of an existing feature document (`Spec: lsh/tasks/<feature>.md, T2`). A supported `Risk: item N` declaration starts a line (optionally after a list marker like `- `) or a sentence (after `.`, `!` or `?` and a space), for example `Risk: item 2 (authorization tokens)`; a declaration after another separator such as `; ` or `,` is not recognized. The launch prompt has no supported `Risk: item N` declaration and no such Spec line: the writer's focused test and suite stand, and you re-run one reported command as the spot check; do not retry the launch, and never add a Risk line or create a feature document only to get a verifier admitted."

const (
	writerPrefix   = "lsh writer admission: "
	verifierPrefix = "lsh verifier admission: "
	shownBytes     = 80
	ellipsis       = "…"
)

// verifierBackstopReached admits a verifier once the parent's measured context
// reaches the backstop (gentle-shell contextBackstopReached); hooks do not see
// the window size, so only the absolute cap applies.
var verifierBackstopReached = func(in Input) bool {
	tokens, ok := oddsignal.TranscriptTokens(in.TranscriptPath)
	return ok && tokens >= oddsignal.BackstopThreshold(0)
}

var (
	headingLine   = regexp.MustCompile(`(?i)^## Allowed edit surfaces[ \t]*$`)
	mdHeading     = regexp.MustCompile(`^ {0,3}#{1,6} `)
	listMarker    = regexp.MustCompile(`^(?:[-*+]|\d+[.)]) +`)
	markerOnly    = regexp.MustCompile(`^(?:[-*+]|\d+[.)])$`)
	quotedRe      = regexp.MustCompile("^`([^`]+)`$")
	tickedRe      = regexp.MustCompile("`[^`]+`")
	invisible     = regexp.MustCompile(`\p{Cc}|\p{Zl}|\p{Zp}`)
	driveOrHome   = regexp.MustCompile(`^(?:[A-Za-z]:|/|~)`)
	spacedAbs     = regexp.MustCompile(`^(?:/|~/|[A-Za-z]:/)`)
	globChars     = regexp.MustCompile(`[?*\[\]{}]`)
	indentedHead  = regexp.MustCompile(`^ +#{1,6} `)
	headingText   = regexp.MustCompile(`^#{1,6}\s`)
	extSuffix     = regexp.MustCompile(`\.[\w-]{1,10}$`)
	pathTail      = regexp.MustCompile(`\.[\w-]{1,10}$|/$|\*$`)
	endPunct      = regexp.MustCompile(`[.:;,!?]$`)
	aliasHeading  = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]`)
	aliasWords    = regexp.MustCompile(`(?i)\b(?:edit[ \t]+surfaces?|allowed[ \t]+(?:edit|files|paths))\b`)
	highRiskItem  = regexp.MustCompile(`(?m)(?:^[ \t]*(?:[-*+][ \t]+)?|[.!?][ \t]+)Risk:[ \t]*item[ \t]+([1-6])(?:\D|\z)`)
	featureDocRef = regexp.MustCompile("(?m)^[ \\t]*(?:[-*+][ \\t]+)?Spec:[ \\t]*`?((?:odd|lsh)/tasks/[^\\s,`()]+\\.md)`?[^\\n]*?\\bT\\d+\\b")
)

func isSpace(r rune) bool { return unicode.IsSpace(r) }

func hasSpace(s string) bool { return strings.IndexFunc(s, isSpace) >= 0 }

func trimLeadingDotSlash(s string) string {
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	return s
}

// stripIndent removes up to three leading spaces.
func stripIndent(s string) string {
	n := len(s) - len(strings.TrimLeft(s, " "))
	return s[min(n, 3):]
}

func isTaskScopedPath(value string, backticked bool) bool {
	n := strings.ReplaceAll(value, `\`, "/")
	if n == "" || strings.HasPrefix(value, "/") || driveOrHome.MatchString(n) || invisible.MatchString(n) || (hasSpace(n) && !backticked) {
		return false
	}
	p := trimLeadingDotSlash(n)
	if p == "" || p == "." || strings.HasPrefix(p, "/") {
		return false
	}
	segs := strings.Split(p, "/")
	for _, s := range segs {
		if s == ".." {
			return false
		}
	}
	return !globChars.MatchString(segs[0])
}

func parseEntry(source string) (path string, valid bool) {
	line := stripIndent(source)
	unlisted := listMarker.ReplaceAllString(line, "")
	q := quotedRe.FindStringSubmatch(unlisted)
	path = unlisted
	if q != nil {
		path = q[1]
	}
	bad := markerOnly.MatchString(line) || (strings.Contains(unlisted, "`") && q == nil) || invisible.MatchString(source) || !isTaskScopedPath(path, q != nil)
	return path, !bad
}

// splitSpace splits like JS split(/\p{White_Space}+/u): edge whitespace yields empty ends.
func splitSpace(s string) []string {
	words := strings.FieldsFunc(s, isSpace)
	r := []rune(s)
	if len(r) > 0 && isSpace(r[0]) {
		words = append([]string{""}, words...)
	}
	if len(r) > 0 && isSpace(r[len(r)-1]) {
		words = append(words, "")
	}
	return words
}

func commaParts(text string) []string {
	raw := strings.Split(text, ",")
	var out []string
	for i, p := range raw {
		if i > 0 {
			p = strings.TrimLeftFunc(p, isSpace)
		}
		if i < len(raw)-1 {
			p = strings.TrimRightFunc(p, isSpace)
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// entryProblem says why parseEntry rejected source, and the fix.
func entryProblem(source string) string {
	line := stripIndent(source)
	unlisted := listMarker.ReplaceAllString(line, "")
	q := quotedRe.FindStringSubmatch(unlisted)
	path := unlisted
	if q != nil {
		path = q[1]
	}
	switch {
	case markerOnly.MatchString(line):
		return "is a list marker with no path; put the path after it or delete the line"
	case invisible.MatchString(source):
		return "contains a control or line-separator character; retype it without that character"
	case strings.Contains(unlisted, "`") && q == nil:
		if tickedRe.MatchString(unlisted) {
			return "has text outside its backticked path; move that text below another Markdown heading"
		}
		return "has stray backticks; remove them"
	case indentedHead.MatchString(line):
		return "is a heading indented 4+ spaces, so it does not end the section; start it at the line start"
	case unlisted != line && headingText.MatchString(unlisted):
		return "is text under a list marker, not a path; move it below another Markdown heading, as a line of its own outside the list"
	}
	spaced := q == nil && hasSpace(unlisted)
	normalized := strings.ReplaceAll(path, `\`, "/")
	rel := trimLeadingDotSlash(normalized)
	first := strings.Split(rel, "/")[0]
	abs := strings.HasPrefix(path, "/") || driveOrHome.MatchString(normalized) || strings.HasPrefix(rel, "/")
	if spaced {
		abs = spacedAbs.MatchString(normalized)
	}
	if abs {
		return "is absolute or home-relative; use a repository-relative path"
	}
	if rel == "" || rel == "." {
		return "names the whole repository; list only the paths or narrow globs the task edits"
	}
	for _, s := range strings.Split(rel, "/") {
		if s == ".." {
			return "has a `..` segment; use a path inside the repository"
		}
	}
	if globChars.MatchString(first) && !hasSpace(first) {
		return "starts with a glob, so it spans the whole repository; start with a directory, for example `src/**/*.ts`"
	}
	if !spaced {
		return "is not a narrow repository-relative path or glob; use one"
	}
	if !isTaskScopedPath(unlisted, true) {
		return "is not a path; move it below another Markdown heading"
	}
	words := splitSpace(unlisted)
	head, rest := words[0], unlisted[len(words[0]):]
	pathLike := func(w string) bool {
		return isTaskScopedPath(w, false) && (strings.Contains(w, "/") || extSuffix.MatchString(w))
	}
	if parts := commaParts(unlisted); len(parts) > 1 {
		all := true
		for _, p := range parts {
			all = all && isTaskScopedPath(p, false)
		}
		if all {
			return "lists several paths; put one path per line"
		}
	}
	trimmed := strings.TrimLeftFunc(rest, isSpace)
	if pathLike(strings.TrimSuffix(head, ":")) && (strings.HasSuffix(head, ":") || (len(trimmed) < len(rest) && hasAnyPrefix(trimmed, "#", "//", "(", "—", "–", "-", ":"))) {
		return "has text after the path; move that text below another Markdown heading"
	}
	if len(words) == 2 && strings.HasSuffix(head, ":") && pathLike(words[1]) {
		return "has a label before the path; keep only the path"
	}
	if !strings.HasSuffix(head, ":") && !endPunct.MatchString(unlisted) && pathTail.MatchString(words[len(words)-1]) {
		return "has spaces outside backticks; if it is one path, wrap the whole entry in backticks, otherwise move it below another Markdown heading"
	}
	return "looks like prose; move it below another Markdown heading"
}

var maskWords = []string{"key", "token", "secret", "password", "passwd", "pwd", "credential", "credentials", "auth"}

func isWord(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_'
}
func isLabel(r rune) bool   { return isWord(r) || r == '.' || r == '-' }
func isToken(r rune) bool   { return isWord(r) || r == '+' || r == '=' || r == '-' }
func isRESpace(r rune) bool { return unicode.IsSpace(r) || r == 0xFEFF }

// maskValues hides credential-looking assignment values and long digit-bearing tokens.
func maskValues(text string) string {
	t := []rune(text)
	masked := t
	for i := 0; i < len(t); {
		if !isLabel(t[i]) {
			i++
			continue
		}
		start := i
		for i < len(t) && isLabel(t[i]) {
			i++
		}
		tail := strings.ToLower(string(t[max(start, i-11):i]))
		found := false
		for _, w := range maskWords {
			found = found || strings.HasSuffix(tail, w)
		}
		if !found {
			continue
		}
		v := i
		for v < len(t) && isRESpace(t[v]) {
			v++
		}
		if v >= len(t) || (t[v] != ':' && t[v] != '=') {
			continue
		}
		v++
		for v < len(t) && isRESpace(t[v]) {
			v++
		}
		end := v
		for end < len(t) && t[end] != '\n' && t[end] != '\r' && t[end] != 0x2028 && t[end] != 0x2029 {
			end++
		}
		masked = append(append(append([]rune{}, t[:v]...), []rune("***")...), t[end:]...)
		break
	}
	var b strings.Builder
	for i := 0; i < len(masked); {
		start := i
		for i < len(masked) && isToken(masked[i]) {
			i++
		}
		if i == start {
			b.WriteRune(masked[i])
			i++
			continue
		}
		run := string(masked[start:i])
		if i-start >= 24 && strings.ContainsAny(run, "0123456789") {
			run = "***"
		}
		b.WriteString(run)
	}
	return b.String()
}

// shownEntry quotes an offending line without echoing credentials or an unbounded line.
func shownEntry(line string) string {
	text := maskValues(strings.Trim(line, " "))
	text = invisible.ReplaceAllStringFunc(text, func(c string) string { return fmt.Sprintf(`\u%04x`, []rune(c)[0]) })
	if len(text) <= shownBytes {
		return text
	}
	var shown strings.Builder
	bytes := len(ellipsis)
	for _, r := range text {
		bytes += len(string(r))
		if bytes > shownBytes {
			break
		}
		shown.WriteRune(r)
	}
	return shown.String() + ellipsis
}

// ParseAllowedEditSurfaces returns the declared paths, or the problem to fix.
// Prose cannot close the section; repeated sections must agree exactly.
func ParseAllowedEditSurfaces(prompt string) (paths []string, problem string) {
	lines := strings.Split(prompt, "\n")
	var expected []string
	haveExpected := false
	section := 0
	for i := range lines {
		if !headingLine.MatchString(strings.TrimSuffix(lines[i], "\r")) {
			continue
		}
		section++
		var entries []string
		for _, l := range lines[i+1:] {
			l = strings.TrimSuffix(l, "\r")
			if mdHeading.MatchString(l) {
				break
			}
			if l = strings.TrimRight(l, " "); l != "" {
				entries = append(entries, l)
			}
		}
		if len(entries) == 0 {
			return nil, "The `## Allowed edit surfaces` section has no entries; add one path per line before the next heading."
		}
		var got []string
		first, more := -1, 0
		for n, e := range entries {
			p, ok := parseEntry(e)
			switch {
			case ok:
				got = append(got, p)
			case first < 0:
				first = n
			default:
				more++
			}
		}
		if first >= 0 {
			pos := fmt.Sprintf("non-empty line %d", first+1)
			if section > 1 {
				pos += fmt.Sprintf(" of section %d", section)
			}
			tail := ""
			if more == 1 {
				tail = " 1 more invalid line follows."
			} else if more > 1 {
				tail = fmt.Sprintf(" %d more invalid lines follow.", more)
			}
			return nil, fmt.Sprintf(`Allowed edit surfaces entry "%s" (%s) %s.%s`, shownEntry(entries[first]), pos, entryProblem(entries[first]), tail)
		}
		unique := uniqueSorted(got)
		if haveExpected {
			var diff []string
			for _, p := range expected {
				if !contains(unique, p) {
					diff = append(diff, p)
				}
			}
			for _, p := range unique {
				if !contains(expected, p) {
					diff = append(diff, p)
				}
			}
			if len(diff) > 0 {
				sort.Strings(diff)
				return nil, fmt.Sprintf("Repeated `## Allowed edit surfaces` sections disagree on \"%s\"; keep one section or list the same entries in each.", shownEntry(diff[0]))
			}
		}
		expected, haveExpected = unique, true
	}
	if haveExpected {
		return expected, ""
	}
	for _, l := range lines {
		l = strings.TrimSuffix(l, "\r")
		if aliasHeading.MatchString(l) && aliasWords.MatchString(l) {
			return nil, fmt.Sprintf("No `## Allowed edit surfaces` heading was found; \"%s\" is close: rename it to exactly `## Allowed edit surfaces`.", shownEntry(l))
		}
	}
	return nil, "No `## Allowed edit surfaces` heading was found; add it with one path per line."
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// subagentLaunch returns the subagent_type and prompt of an Agent/Task call.
func subagentLaunch(in Input) (kind, prompt string, ok bool) {
	if in.ToolName != "Agent" && in.ToolName != "Task" {
		return "", "", false
	}
	kind, _ = in.ToolInput["subagent_type"].(string)
	prompt, _ = in.ToolInput["prompt"].(string)
	return kind, prompt, true
}

// checkWriterAdmission denies an lsh-work or lsh-fix launch without a valid
// `## Allowed edit surfaces` section in its prompt.
func checkWriterAdmission(in Input) Decision {
	kind, prompt, ok := subagentLaunch(in)
	if !ok || (kind != "lsh-work" && kind != "lsh-fix") {
		return Decision{}
	}
	if _, problem := ParseAllowedEditSurfaces(prompt); problem != "" {
		return Decision{Action: Deny, Reason: writerPrefix + problem + " " + WRITER_EDIT_SURFACE_REJECTION}
	}
	return Decision{}
}

// DeclaredHighRiskItem returns the first `Risk: item N` (N in 1-6) the text declares.
func DeclaredHighRiskItem(text string) (int, bool) {
	m := highRiskItem.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, true
}

// NamesExistingFeatureDocumentTask reports a `Spec: lsh|odd/tasks/<doc>.md, T<n>`
// line naming a regular file under that tasks directory of root.
func NamesExistingFeatureDocumentTask(prompt, root string) bool {
	if root == "" {
		return false
	}
	for _, m := range featureDocRef.FindAllStringSubmatch(prompt, -1) {
		if featureDocumentExists(root, m[1]) {
			return true
		}
	}
	return false
}

// featureDocumentExists resolves symlinks on both sides so a document linked
// from outside the root never admits a launch.
func featureDocumentExists(root, rel string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	tasksDir, err := filepath.EvalSymlinks(filepath.Join(realRoot, strings.SplitN(rel, "/", 2)[0], "tasks"))
	if err != nil {
		return false
	}
	target, err := filepath.EvalSymlinks(filepath.Join(realRoot, rel))
	if err != nil {
		return false
	}
	outside := func(p string) bool { return p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator)) }
	r1, e1 := filepath.Rel(realRoot, tasksDir)
	r2, e2 := filepath.Rel(tasksDir, target)
	if e1 != nil || e2 != nil || outside(r1) || r2 == "." || outside(r2) || filepath.IsAbs(r2) {
		return false
	}
	st, err := os.Stat(target)
	return err == nil && st.Mode().IsRegular()
}

// checkVerifierAdmission denies an lsh-verify launch whose prompt declares no
// `Risk: item N` and names no task of an existing feature document.
func checkVerifierAdmission(in Input) Decision {
	kind, prompt, ok := subagentLaunch(in)
	if !ok || kind != "lsh-verify" {
		return Decision{}
	}
	if _, found := DeclaredHighRiskItem(prompt); found || NamesExistingFeatureDocumentTask(prompt, in.Cwd) || verifierBackstopReached(in) {
		return Decision{}
	}
	return Decision{Action: Deny, Reason: verifierPrefix + VERIFIER_RISK_REJECTION}
}
