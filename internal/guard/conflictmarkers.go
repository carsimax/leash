package guard

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	cmShown        = 5
	cmBudget       = 5 * time.Second
	cmMaxFiles     = 200
	cmMaxUntracked = 1024 * 1024
	cmEmptyTree    = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	cmCandidate    = "-G^[<>][<>]"
	cmReasonPrefix = "lsh safety policy blocked the command. "
	cmReasonSuffix = " Ask the user for an explicit safer plan."
)

// cmToken is a lexed shell word or operator. redirect is "", "complete"
// (operator and target in one word) or "target" (the next word is the target).
type cmToken struct {
	value    string
	operator bool
	redirect string
}

// cmStaging describes what an earlier `git add` in the same command stages.
type cmStaging struct {
	pathspecs                 []string
	tracked, untracked, force bool
}

// cmSource is content a commit records: the index, or worktree paths.
type cmSource struct {
	worktree         bool
	pathspecs        []string
	untracked, force bool
}

type cmCheck struct {
	directory string
	sources   []cmSource
	staged    []cmStaging
}

type cmLine struct {
	line int
	text string
}

type cmFile struct {
	path  string
	lines []cmLine
}

type cmGit struct{ ctx context.Context }

var (
	cmTokenRE      = regexp.MustCompile(`(?:"(?:\\.|[^"\\])*"|'[^']*'|\\.|[<>]&|&>|>\||[^\s;&|()'"\\])+|&&|\|\||[;&|()\n]`)
	cmOperatorRE   = regexp.MustCompile(`^(?:&&|\|\||[;&|()\n])$`)
	cmRedirectRE   = regexp.MustCompile(`^\d*(?:&>|[<>])`)
	cmTargetRE     = regexp.MustCompile(`^\d*(?:&>>?|[<>]{1,2}&?|>\|)$`)
	cmHeredocRE    = regexp.MustCompile(`<<-?\s*(['"]?)([A-Za-z_]\w*)(['"]?)[^\n]*`)
	cmAssignRE     = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	cmValueOptRE   = regexp.MustCompile(`^(?:-[mFCct]|--(?:message|file|reuse-message|reedit-message|template|author|date|cleanup|fixup|squash|trailer))$`)
	cmHunkNewStart = regexp.MustCompile(`\+(\d+)`)
	cmScrubbedEnv  = setOf("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_PREFIX")
	cmAddUnpredictable = setOf("--patch", "--interactive", "--edit", "--intent-to-add", "--renormalize", "--refresh")
	cmSequencers       = setOf("merge", "rebase", "cherry-pick", "revert", "am")
)

// checkConflictMarkers denies a primary-session commit that would record a
// full set of unresolved conflict markers.
func checkConflictMarkers(in Input) Decision {
	command := shellCommand(in)
	if command == "" || in.AgentID != "" {
		return Decision{}
	}
	if reason := checkDeliveryConflictMarkers(in.Cwd, command); reason != "" {
		return Decision{Action: Deny, Reason: cmReasonPrefix + reason + cmReasonSuffix}
	}
	return Decision{}
}

// cmJoinContinuations removes backslash-newline pairs outside single quotes.
func cmJoinContinuations(command string) string {
	var b strings.Builder
	b.Grow(len(command))
	single, double := false, false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if c == '\\' && !single {
			if i+1 < len(command) && command[i+1] == '\n' {
				i++
				continue
			}
			b.WriteByte(c)
			if i+1 < len(command) {
				i++
				b.WriteByte(command[i])
			}
			continue
		}
		if c == '\'' && !double {
			single = !single
		} else if c == '"' && !single {
			double = !double
		}
		b.WriteByte(c)
	}
	return b.String()
}

// cmUnquote removes shell quoting from one word.
func cmUnquote(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch c {
		case '\'':
			j := i + 1
			for j < len(raw) && raw[j] != '\'' {
				b.WriteByte(raw[j])
				j++
			}
			i = j
		case '"':
			j := i + 1
			for j < len(raw) && raw[j] != '"' {
				if raw[j] == '\\' && j+1 < len(raw) && strings.IndexByte("\"\\$`", raw[j+1]) >= 0 {
					b.WriteByte(raw[j+1])
					j += 2
					continue
				}
				b.WriteByte(raw[j])
				j++
			}
			i = j
		case '\\':
			if i+1 < len(raw) {
				i++
				b.WriteByte(raw[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func cmTokenize(command string) []cmToken {
	var out []cmToken
	for _, raw := range cmTokenRE.FindAllString(command, -1) {
		if cmOperatorRE.MatchString(raw) {
			out = append(out, cmToken{value: raw, operator: true})
			continue
		}
		t := cmToken{value: cmUnquote(raw)}
		if cmRedirectRE.MatchString(raw) {
			if cmTargetRE.MatchString(raw) {
				t.redirect = "target"
			} else {
				t.redirect = "complete"
			}
		}
		out = append(out, t)
	}
	return out
}

// cmStripHeredocs drops heredoc bodies and their delimiter lines so their
// text is never read as commands.
func cmStripHeredocs(s string) string {
	var b strings.Builder
	pos := 0
	for {
		loc := cmHeredocRE.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			b.WriteString(s[pos:])
			return b.String()
		}
		hs, he := pos+loc[0], pos+loc[1]
		open := s[pos+loc[2] : pos+loc[3]]
		name := s[pos+loc[4] : pos+loc[5]]
		closing := s[pos+loc[6] : pos+loc[7]]
		if open != closing {
			b.WriteString(s[pos : hs+2])
			pos = hs + 2
			continue
		}
		rest := s[he:]
		delim := regexp.MustCompile(`\n\s*` + regexp.QuoteMeta(name) + `(?:\n|\)|\z)`)
		m := delim.FindStringIndex(rest)
		if m == nil || !strings.HasPrefix(rest, "\n") {
			b.WriteString(s[pos:he])
			pos = he
			continue
		}
		b.WriteString(s[pos:he])
		next := he + m[1]
		if m[1] > m[0] {
			if last := rest[m[1]-1]; last == '\n' || last == ')' {
				next--
			}
		}
		pos = next
	}
}

// cmLiteral reports a word whose value the shell would not expand.
func cmLiteral(v string) bool {
	return v != "" && !strings.ContainsAny(v, "\n\r$`~*?[]") && !strings.HasPrefix(v, "-")
}

func cmResolve(dir, arg string) string {
	if filepath.IsAbs(arg) {
		return filepath.Clean(arg)
	}
	return filepath.Join(dir, arg)
}

func cmContains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// conflictMarkerChecks derives what each commit-like segment of the command
// would record, following `cd` and `git -C` when they are predictable.
func conflictMarkerChecks(command, cwd string) []cmCheck {
	toks := cmTokenize(cmStripHeredocs(cmJoinContinuations(command)))
	scoped := true
	for _, t := range toks {
		if t.operator && (t.value == "|" || t.value == "&" || t.value == "(" || t.value == ")") {
			scoped = false
		}
	}
	directory := cwd
	stagings := map[string][]*cmStaging{}
	var checks []cmCheck

	var segments [][]cmToken
	start := 0
	for i := 0; i <= len(toks); i++ {
		if i < len(toks) && !toks[i].operator {
			continue
		}
		segments = append(segments, toks[start:i])
		start = i + 1
	}

	for _, seg := range segments {
		var words []string
		skipTarget := false
		for _, t := range seg {
			if skipTarget {
				skipTarget = false
				continue
			}
			if t.redirect == "target" {
				skipTarget = true
				continue
			}
			if t.redirect != "" {
				continue
			}
			words = append(words, t.value)
		}

		i := 0
		ignored := false
		for i < len(words) && cmAssignRE.MatchString(words[i]) {
			if strings.HasPrefix(strings.ToUpper(words[i]), "GIT_") {
				ignored = true
			}
			i++
		}
		if ignored || i >= len(words) {
			continue
		}
		if (words[i] == "builtin" || words[i] == "command") && i+1 < len(words) {
			if strings.HasPrefix(words[i+1], "-") {
				directory = ""
				continue
			}
			i++
		}
		name := words[i]
		if k := strings.LastIndex(name, "/"); k >= 0 {
			name = name[k+1:]
		}
		args := words[i+1:]

		switch name {
		case "cd", "pushd", "popd":
			if scoped && name == "cd" && directory != "" && len(args) == 1 && cmLiteral(args[0]) {
				directory = cmResolve(directory, args[0])
			} else {
				directory = ""
			}
			continue
		case "git":
		default:
			continue
		}
		if directory == "" {
			continue
		}

		target, known := directory, true
		k := 0
		for k < len(args) && known && strings.HasPrefix(args[k], "-") {
			a := args[k]
			switch {
			case a == "-C":
				if k+1 < len(args) && cmLiteral(args[k+1]) {
					target = cmResolve(target, args[k+1])
				} else {
					known = false
				}
				k += 2
			case strings.HasPrefix(a, "-C"):
				if cmLiteral(a[2:]) {
					target = cmResolve(target, a[2:])
				} else {
					known = false
				}
				k++
			case a == "-c":
				k += 2
			case a == "--git-dir" || a == "--work-tree" || a == "--namespace" ||
				strings.HasPrefix(a, "--git-dir=") || strings.HasPrefix(a, "--work-tree=") || strings.HasPrefix(a, "--namespace="):
				known = false
			default:
				k++
			}
		}
		if !known || k >= len(args) {
			continue
		}
		sub, rest := args[k], args[k+1:]
		switch {
		case sub == "add" || sub == "stage":
			stagings[target] = append(stagings[target], cmAddStaging(rest))
		case sub == "commit":
			if c, ok := cmCommitCheck(rest, target, stagings[target]); ok {
				checks = append(checks, c)
			}
		case cmSequencers[sub] && cmContains(rest, "--continue"):
			c := cmCheck{directory: target, sources: []cmSource{{}}}
			for _, st := range stagings[target] {
				if st != nil {
					c.staged = append(c.staged, *st)
				}
			}
			checks = append(checks, c)
		}
	}
	return checks
}

// cmAddStaging predicts what `git add <args>` stages, or nil when it cannot.
func cmAddStaging(args []string) *cmStaging {
	var pathspecs []string
	all, update, force, dryRun := false, false, false, false
	afterDashes := false
	for _, a := range args {
		if afterDashes || !strings.HasPrefix(a, "-") {
			if !cmLiteral(a) || strings.HasPrefix(a, ":") {
				return nil
			}
			pathspecs = append(pathspecs, a)
			continue
		}
		if a == "--" {
			afterDashes = true
			continue
		}
		if strings.HasPrefix(a, "--") {
			switch {
			case cmAddUnpredictable[a] || strings.HasPrefix(a, "--pathspec-from-file"):
				return nil
			case a == "--all" || a == "--no-ignore-removal":
				all = true
			case a == "--update":
				update = true
			case a == "--force":
				force = true
			case a == "--dry-run":
				dryRun = true
			}
			continue
		}
		for _, c := range a[1:] {
			switch c {
			case 'p', 'i', 'N', 'e':
				return nil
			case 'A':
				all = true
			case 'u':
				update = true
			case 'f':
				force = true
			case 'n':
				dryRun = true
			}
		}
	}
	if dryRun || (len(pathspecs) == 0 && !all && !update) {
		return &cmStaging{}
	}
	return &cmStaging{pathspecs: pathspecs, tracked: true, untracked: !update, force: force}
}

// cmCommitCheck derives the sources a `git commit <args>` records.
func cmCommitCheck(args []string, directory string, staged []*cmStaging) (cmCheck, bool) {
	var paths []string
	all, include := false, false
	for k := 0; k < len(args); k++ {
		a := args[k]
		if a == "--" {
			paths = append(paths, args[k+1:]...)
			break
		}
		if a == "--dry-run" || strings.HasPrefix(a, "--pathspec-from-file") {
			return cmCheck{}, false
		}
		if cmValueOptRE.MatchString(a) {
			k++
			continue
		}
		if strings.HasPrefix(a, "--") {
			switch a {
			case "--all":
				all = true
			case "--include":
				include = true
			}
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			cluster := a[1:]
			for q := 0; q < len(cluster); q++ {
				c := cluster[q]
				if strings.IndexByte("mFCct", c) >= 0 {
					if q == len(cluster)-1 {
						k++
					}
					break
				}
				if c == 'S' || c == 'u' {
					break
				}
				if c == 'a' {
					all = true
				}
				if c == 'i' {
					include = true
				}
			}
			continue
		}
		paths = append(paths, a)
	}
	c := cmCheck{directory: directory}
	if len(paths) > 0 && !include {
		c.sources = []cmSource{{worktree: true, pathspecs: paths}}
		return c, true
	}
	if len(paths) > 0 {
		c.sources = append(c.sources, cmSource{worktree: true, pathspecs: paths})
	}
	if all {
		c.sources = append(c.sources, cmSource{worktree: true})
	} else {
		c.sources = append(c.sources, cmSource{})
	}
	for _, st := range staged {
		if st != nil {
			c.staged = append(c.staged, *st)
		}
	}
	return c, true
}

func cmIsCandidate(text string) bool {
	return len(text) >= 2 && strings.IndexByte("<=>", text[0]) >= 0 && text[1] == text[0]
}

// addedMarkerLines returns the added lines of a -U0 diff that could be
// conflict markers, numbered on the new side.
func addedMarkerLines(diff string) []cmLine {
	var out []cmLine
	inHunk := false
	n := 0
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "@@ ") {
			inHunk = true
			n = 0
			if m := cmHunkNewStart.FindStringSubmatch(line); m != nil {
				n, _ = strconv.Atoi(m[1])
			}
			continue
		}
		if !inHunk || !strings.HasPrefix(line, "+") {
			continue
		}
		text := strings.TrimSuffix(line[1:], "\r")
		if cmIsCandidate(text) {
			out = append(out, cmLine{line: n, text: text})
		}
		n++
	}
	return out
}

// conflictMarkerFindings reports opening markers of files that also gain a
// closing marker, as "path:line".
func conflictMarkerFindings(added []cmFile, sizes map[string]int) []string {
	var out []string
	for _, f := range added {
		size := 7
		if s, ok := sizes[f.path]; ok {
			size = s
		}
		opening := strings.Repeat("<", size) + " "
		closing := strings.Repeat(">", size) + " "
		hasClosing := false
		for _, l := range f.lines {
			if strings.HasPrefix(l.text, closing) {
				hasClosing = true
				break
			}
		}
		if !hasClosing {
			continue
		}
		for _, l := range f.lines {
			if strings.HasPrefix(l.text, opening) {
				out = append(out, fmt.Sprintf("%s:%d", f.path, l.line))
			}
		}
	}
	return out
}

func (g cmGit) run(dir string, args ...string) (string, bool) {
	cmd := exec.CommandContext(g.ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = cmGitEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

// cmGitEnv is the process environment without variables that would point
// git at another repository, index or object store.
func cmGitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if cmScrubbedEnv[name] {
			continue
		}
		env = append(env, kv)
	}
	return env
}

func cmPrintable(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			fmt.Fprintf(&b, `\x%02x`, c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func cmNulList(out string) []string {
	var list []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			list = append(list, p)
		}
	}
	return list
}

// cmUntrackedLines reads an untracked file and returns its candidate lines.
func cmUntrackedLines(path string) []cmLine {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > cmMaxUntracked {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > cmMaxUntracked {
		return nil
	}
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	for _, c := range head {
		if c == 0 {
			return nil
		}
	}
	var out []cmLine
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if cmIsCandidate(line) {
			out = append(out, cmLine{line: i + 1, text: line})
		}
	}
	return out
}

// cmMarkerSizes reads conflict-marker-size attributes for paths.
func cmMarkerSizes(g cmGit, top string, paths []string) (map[string]int, bool) {
	sizes := map[string]int{}
	if len(paths) == 0 {
		return sizes, true
	}
	out, ok := g.run(top, append([]string{"check-attr", "-z", "conflict-marker-size", "--"}, paths...)...)
	if !ok {
		return nil, false
	}
	fields := strings.Split(out, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if n, err := strconv.Atoi(fields[i+2]); err == nil && n > 0 {
			sizes[fields[i]] = n
		}
	}
	return sizes, true
}

// cmAddedBy collects the candidate lines a source adds against base.
func cmAddedBy(g cmGit, top, directory string, src cmSource, base string, replaced map[string]bool) ([]cmFile, bool) {
	args := []string{"--no-pager", "-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv",
		"--no-color", "--no-relative", "--no-renames", "--name-only", "-z", cmCandidate}
	if !src.worktree {
		args = append(args, "--cached")
	}
	args = append(args, base, "--")
	if src.worktree {
		args = append(args, src.pathspecs...)
	}
	out, ok := g.run(directory, args...)
	if !ok {
		return nil, false
	}
	var names []string
	for _, n := range cmNulList(out) {
		if !src.worktree && replaced[n] {
			continue
		}
		names = append(names, n)
	}
	if len(names) > cmMaxFiles {
		names = names[:cmMaxFiles]
	}
	var files []cmFile
	for _, name := range names {
		diffArgs := []string{"--literal-pathspecs", "--no-pager", "-c", "core.quotepath=false", "diff", "--no-ext-diff",
			"--no-textconv", "--no-color", "--no-relative", "--no-renames", "-U0"}
		if !src.worktree {
			diffArgs = append(diffArgs, "--cached")
		}
		diffArgs = append(diffArgs, base, "--", name)
		d, ok := g.run(top, diffArgs...)
		if !ok {
			return nil, false
		}
		if lines := addedMarkerLines(d); len(lines) > 0 {
			files = append(files, cmFile{path: name, lines: lines})
		}
	}
	if src.worktree && src.untracked {
		lsArgs := []string{"ls-files", "-z", "--full-name", "--others"}
		if !src.force {
			lsArgs = append(lsArgs, "--exclude-standard")
		}
		lsArgs = append(lsArgs, "--")
		lsArgs = append(lsArgs, src.pathspecs...)
		out, ok := g.run(directory, lsArgs...)
		if !ok {
			return nil, false
		}
		untracked := cmNulList(out)
		if len(untracked) > cmMaxFiles {
			untracked = untracked[:cmMaxFiles]
		}
		for _, p := range untracked {
			if lines := cmUntrackedLines(filepath.Join(top, p)); len(lines) > 0 {
				files = append(files, cmFile{path: p, lines: lines})
			}
		}
	}
	return files, true
}

// cmCovered collects findings of one source against base.
func cmCovered(g cmGit, top, directory string, src cmSource, base string, replaced map[string]bool) ([]string, map[string]bool, bool) {
	files, ok := cmAddedBy(g, top, directory, src, base, replaced)
	if !ok {
		return nil, nil, false
	}
	var paths []string
	added := map[string]bool{}
	for _, f := range files {
		paths = append(paths, f.path)
		for _, l := range f.lines {
			added[fmt.Sprintf("%s:%d", f.path, l.line)] = true
		}
	}
	sizes, ok := cmMarkerSizes(g, top, paths)
	if !ok {
		return nil, nil, false
	}
	return conflictMarkerFindings(files, sizes), added, true
}

func cmVerified(g cmGit, top, ref string) (string, bool) {
	out, ok := g.run(top, "rev-parse", "-q", "--verify", ref+"^{commit}")
	out = strings.TrimSpace(out)
	return out, ok && out != ""
}

// cmFindingsFor runs git for one check. ok is false on any git failure.
func cmFindingsFor(g cmGit, c cmCheck) ([]string, bool) {
	top, ok := g.run(c.directory, "rev-parse", "--show-toplevel")
	top = strings.TrimSpace(top)
	if !ok || top == "" {
		return nil, false
	}
	head, ok := cmVerified(g, top, "HEAD")
	if !ok {
		head = cmEmptyTree
	}
	second := ""
	for _, ref := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"} {
		if v, ok := cmVerified(g, top, ref); ok {
			second = v
			break
		}
	}

	sources := append([]cmSource(nil), c.sources...)
	replaceAll := false
	replaced := map[string]bool{}
	for _, st := range c.staged {
		if !st.tracked {
			continue
		}
		sources = append(sources, cmSource{worktree: true, pathspecs: st.pathspecs, untracked: st.untracked, force: st.force})
		if len(st.pathspecs) == 0 {
			replaceAll = true
			continue
		}
		out, ok := g.run(c.directory, append([]string{"ls-files", "-z", "--full-name", "--"}, st.pathspecs...)...)
		if !ok {
			return nil, false
		}
		for _, p := range cmNulList(out) {
			replaced[p] = true
		}
	}

	var findings []string
	seen := map[string]bool{}
	for _, src := range sources {
		if !src.worktree && replaceAll {
			continue
		}
		found, _, ok := cmCovered(g, top, c.directory, src, head, replaced)
		if !ok {
			return nil, false
		}
		if len(found) > 0 && second != "" {
			_, other, ok := cmCovered(g, top, c.directory, src, second, replaced)
			if !ok {
				return nil, false
			}
			var kept []string
			for _, f := range found {
				if other[f] {
					kept = append(kept, f)
				}
			}
			found = kept
		}
		for _, f := range found {
			if !seen[f] {
				seen[f] = true
				findings = append(findings, f)
			}
		}
	}
	return findings, true
}

// checkDeliveryConflictMarkers returns the reason text (without the shared
// prefix and suffix) when a commit in command would add conflict markers.
func checkDeliveryConflictMarkers(cwd, command string) string {
	checks := conflictMarkerChecks(command, cwd)
	if len(checks) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), cmBudget)
	defer cancel()
	g := cmGit{ctx: ctx}
	for _, c := range checks {
		findings, ok := cmFindingsFor(g, c)
		if !ok {
			return ""
		}
		if len(findings) == 0 {
			continue
		}
		shown := findings
		if len(shown) > cmShown {
			shown = shown[:cmShown]
		}
		parts := make([]string, len(shown))
		for i, f := range shown {
			parts[i] = cmPrintable(f)
		}
		list := strings.Join(parts, ", ")
		if more := len(findings) - len(shown); more > 0 {
			list += fmt.Sprintf(", and %d more", more)
		}
		return "Conflict markers: this commit would add unresolved conflict markers (<<<<<<< ... >>>>>>>) at " + list +
			". This command was not run. Resolve the markers and stage the result, then retry. " +
			"A file that holds markers on purpose is exempted by a `conflict-marker-size` attribute in `.gitattributes`."
	}
	return ""
}
