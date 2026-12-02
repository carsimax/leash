package guard

// Port of gentle-shell lib/delivery-conflict-markers.ts: a mechanical guard that
// refuses a `git commit` (or a sequencer `--continue`) whose recorded content ADDS
// a full set of conflict markers, including what a `git add` earlier in the same
// command would stage. Pushes are not checked. Every git error, unparsed shape or
// timeout means "no opinion".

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
	cmShown          = 5
	cmBudget         = 5 * time.Second
	cmMaxFiles       = 200
	cmMaxUntracked   = 1024 * 1024
	cmEmptyTree      = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	cmCandidate      = "-G^[<>][<>]"
	cmReasonPrefix   = "lsh safety policy blocked the command. "
	cmReasonSuffix   = " Ask the user for an explicit safer plan."
	cmValueOptionsRE = `^(?:-[mFCct]|--(?:message|file|reuse-message|reedit-message|template|author|date|cleanup|fixup|squash|trailer))$`
)

var (
	cmValueOption  = regexp.MustCompile(cmValueOptionsRE)
	cmSequencers   = map[string]bool{"merge": true, "rebase": true, "cherry-pick": true, "revert": true, "am": true}
	cmSecondSides  = []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"}
	cmDiff         = []string{"--no-pager", "-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-relative", "--no-renames"}
	cmTokenRE      = regexp.MustCompile(`(?:"(?:\\.|[^"\\])*"|'[^']*'|\\.|[<>]&|&>|>\||[^\s;&|()'"\\])+|&&|\|\||[;&|()\n]`)
	cmOperatorRE   = regexp.MustCompile(`^(?:&&|\|\||[;&|()\n])$`)
	cmRedirStartRE = regexp.MustCompile(`^\d*(?:&>|[<>])`)
	cmRedirTargRE  = regexp.MustCompile(`^\d*(?:&>>?|[<>]{1,2}&?|>\|)$`)
	cmHeredocRE    = regexp.MustCompile(`<<-?\s*(['"]?)([A-Za-z_]\w*)(['"]?)[^\n]*`)
	cmAssignRE     = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	cmGitEnvRE     = regexp.MustCompile(`(?i)^GIT_`)
	cmAddedOptsRE  = regexp.MustCompile(`^(?:--patch|--interactive|--edit|--intent-to-add|--pathspec-from-file.*|--renormalize|--refresh)$`)
	cmHunkRE       = regexp.MustCompile(`\+(\d+)`)
)

type cmToken struct {
	value    string
	operator bool
	redirect string // "", "complete" or "target"
}

// cmStaging is what a `git add` earlier in the same command would stage.
type cmStaging struct {
	pathspecs                 []string
	tracked, untracked, force bool
}

// cmSource is the content a commit records: the index, or worktree content.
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

// cmFile keeps the first-seen order of paths, which the findings follow.
type cmFile struct {
	path  string
	lines []cmLine
}

func checkConflictMarkers(in Input) Decision {
	command := shellCommand(in)
	// Primary session only, as in gentle-shell.
	if command == "" || in.AgentID != "" {
		return Decision{}
	}
	if reason := checkDeliveryConflictMarkers(in.Cwd, command); reason != "" {
		return Decision{Action: Deny, Reason: cmReasonPrefix + reason + cmReasonSuffix}
	}
	return Decision{}
}

// cmJoinContinuations removes backslash-newline continuations outside single quotes.
func cmJoinContinuations(command string) string {
	var out strings.Builder
	single, double := false, false
	for at := 0; at < len(command); at++ {
		c := command[at]
		if c == '\\' && !single {
			if at+1 < len(command) && command[at+1] == '\n' {
				at++
				continue
			}
			end := min(at+2, len(command))
			out.WriteString(command[at:end])
			at++
			continue
		}
		if c == '\'' && !double {
			single = !single
		} else if c == '"' && !single {
			double = !double
		}
		out.WriteByte(c)
	}
	return out.String()
}

// cmUnquote strips quotes and escapes from one raw word.
func cmUnquote(raw string) string {
	var out strings.Builder
	for at := 0; at < len(raw); at++ {
		switch c := raw[at]; c {
		case '"':
			at++
			for at < len(raw) && raw[at] != '"' {
				if raw[at] == '\\' && at+1 < len(raw) {
					if strings.IndexByte("\"\\$`", raw[at+1]) < 0 {
						out.WriteByte('\\')
					}
					at++
				}
				out.WriteByte(raw[at])
				at++
			}
		case '\'':
			at++
			for at < len(raw) && raw[at] != '\'' {
				out.WriteByte(raw[at])
				at++
			}
		case '\\':
			if at+1 < len(raw) {
				at++
				out.WriteByte(raw[at])
			}
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

func cmTokenize(command string) []cmToken {
	var tokens []cmToken
	for _, raw := range cmTokenRE.FindAllString(cmJoinContinuations(command), -1) {
		op := cmOperatorRE.MatchString(raw)
		t := cmToken{operator: op}
		if op {
			t.value = raw
		} else {
			if cmRedirStartRE.MatchString(raw) {
				t.redirect = "complete"
				if cmRedirTargRE.MatchString(raw) {
					t.redirect = "target"
				}
			}
			t.value = cmUnquote(raw)
		}
		tokens = append(tokens, t)
	}
	return tokens
}

// cmStripHeredocs blanks heredoc bodies (a commit message, a script): they are data.
func cmStripHeredocs(s string) string {
	var out strings.Builder
	for {
		m := cmHeredocRE.FindStringSubmatchIndex(s)
		if m == nil {
			break
		}
		if s[m[2]:m[3]] != s[m[6]:m[7]] { // mismatched quotes: not a delimiter
			out.WriteString(s[:m[0]+2])
			s = s[m[0]+2:]
			continue
		}
		delim := s[m[4]:m[5]]
		end := regexp.MustCompile(`\n\s*` + regexp.QuoteMeta(delim) + `(?:\n|\)|\z)`)
		rest := s[m[1]:]
		loc := end.FindStringIndex(rest)
		if loc == nil || !strings.HasPrefix(rest, "\n") {
			out.WriteString(s[:m[1]])
			s = rest
			continue
		}
		stop := loc[1]
		if rest[stop-1] == '\n' || rest[stop-1] == ')' { // lookahead char stays
			stop--
		}
		out.WriteString(s[:m[1]])
		s = rest[stop:]
	}
	out.WriteString(s)
	return out.String()
}

func cmLiteral(v string) bool {
	return v != "" && !strings.ContainsAny(v, "\n\r$`~*?[]") && !strings.HasPrefix(v, "-")
}

func cmResolve(dir, arg string) string {
	if filepath.IsAbs(arg) {
		return filepath.Clean(arg)
	}
	return filepath.Join(dir, arg)
}

// conflictMarkerChecks returns the commit-like segments of the command with their
// literal directory and the staging that precedes them; anything unclear is skipped.
func conflictMarkerChecks(command, cwd string) []cmCheck {
	tokens := cmTokenize(cmStripHeredocs(command))
	// cd persists through `;`, `&&` and `||`, but not across pipes, jobs or subshells.
	scoped := true
	for _, t := range tokens {
		if t.operator && strings.Contains("|&()", t.value) && len(t.value) == 1 {
			scoped = false
		}
	}
	var checks []cmCheck
	staging := map[string][]*cmStaging{} // nil entry: an add this guard cannot predict
	directory := cwd
	start := 0
	for end := 0; end <= len(tokens); end++ {
		if end < len(tokens) && !tokens[end].operator {
			continue
		}
		var words []string
		for at, t := range tokens[start:end] {
			if t.redirect != "" || (at > 0 && tokens[start+at-1].redirect == "target") {
				continue
			}
			words = append(words, t.value)
		}
		start = end + 1
		head := 0
		for head < len(words) && cmAssignRE.MatchString(words[head]) {
			if cmGitEnvRE.MatchString(words[head]) {
				head = len(words) // ambient git redirect: not ours to guess
			}
			head++
		}
		word := func(i int) string {
			if i < len(words) {
				return words[i]
			}
			return ""
		}
		if (word(head) == "builtin" || word(head) == "command") && head+1 < len(words) {
			if strings.HasPrefix(words[head+1], "-") {
				directory = ""
				continue
			}
			head++
		}
		name := word(head)
		name = name[strings.LastIndex(name, "/")+1:]
		var args []string
		if head+1 < len(words) {
			args = words[head+1:]
		}
		if name == "cd" || name == "pushd" || name == "popd" {
			if scoped && name == "cd" && directory != "" && len(args) == 1 && cmLiteral(args[0]) {
				directory = cmResolve(directory, args[0])
			} else {
				directory = ""
			}
			continue
		}
		if name != "git" || directory == "" {
			continue
		}
		target, index := directory, 0
		for index < len(args) && strings.HasPrefix(args[index], "-") {
			opt := args[index]
			switch {
			case opt == "-C":
				if index+1 < len(args) && target != "" && cmLiteral(args[index+1]) {
					target = cmResolve(target, args[index+1])
				} else {
					target = ""
				}
				index += 2
			case strings.HasPrefix(opt, "-C"):
				if target != "" && cmLiteral(opt[2:]) {
					target = cmResolve(target, opt[2:])
				} else {
					target = ""
				}
				index++
			case opt == "-c":
				index += 2
			case regexp.MustCompile(`^--(?:git-dir|work-tree|namespace)(?:=|$)`).MatchString(opt):
				target = ""
				if strings.Contains(opt, "=") {
					index++
				} else {
					index += 2
				}
			default:
				index++
			}
		}
		var subcommand string
		var rest []string
		if index < len(args) {
			subcommand = args[index]
			rest = args[index+1:]
		}
		if target == "" {
			continue
		}
		switch {
		case subcommand == "add" || subcommand == "stage":
			staging[target] = append(staging[target], cmAddStaging(rest))
		case subcommand == "commit":
			if c, ok := cmCommitCheck(rest, target, staging[target]); ok {
				checks = append(checks, c)
			}
		case cmSequencers[subcommand] && cmContains(rest, "--continue"):
			c := cmCheck{directory: target, sources: []cmSource{{}}}
			for _, s := range staging[target] {
				if s != nil {
					c.staged = append(c.staged, *s)
				}
			}
			checks = append(checks, c)
		}
	}
	return checks
}

func cmContains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// cmAddStaging is what `git add <args>` would stage; nil for a shape that cannot be predicted.
func cmAddStaging(args []string) *cmStaging {
	var all, update, force, dryRun bool
	var pathspecs []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			pathspecs = append(pathspecs, args[index+1:]...)
			break
		}
		if cmAddedOptsRE.MatchString(arg) {
			return nil
		}
		switch {
		case arg == "--all" || arg == "--no-ignore-removal":
			all = true
		case arg == "--update":
			update = true
		case arg == "--force":
			force = true
		case arg == "--dry-run":
			dryRun = true
		case len(arg) > 1 && arg[0] == '-' && arg[1] != '-':
			for _, f := range arg[1:] {
				switch f {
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
		case !strings.HasPrefix(arg, "-"):
			pathspecs = append(pathspecs, arg)
		}
	}
	for _, p := range pathspecs {
		if !cmLiteral(p) || strings.HasPrefix(p, ":") {
			return nil
		}
	}
	if dryRun || (len(pathspecs) == 0 && !all && !update) {
		return &cmStaging{}
	}
	return &cmStaging{pathspecs: pathspecs, tracked: true, untracked: !update, force: force}
}

func cmCommitCheck(args []string, directory string, staged []*cmStaging) (cmCheck, bool) {
	var all, include bool
	var paths []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			paths = append(paths, args[index+1:]...)
			break
		}
		if arg == "--dry-run" || strings.HasPrefix(arg, "--pathspec-from-file") {
			return cmCheck{}, false
		}
		switch {
		case arg == "--all":
			all = true
		case arg == "--include":
			include = true
		case cmValueOption.MatchString(arg):
			index++
		case len(arg) > 1 && arg[0] == '-' && arg[1] != '-':
		flags:
			for at := 1; at < len(arg); at++ {
				switch f := arg[at]; {
				case f == 'a':
					all = true
				case f == 'i':
					include = true
				case strings.IndexByte("mFCct", f) >= 0:
					if at == len(arg)-1 {
						index++
					}
					break flags
				case strings.IndexByte("Su", f) >= 0:
					break flags
				}
			}
		case !strings.HasPrefix(arg, "-"):
			paths = append(paths, arg)
		}
	}
	var known []cmStaging
	for _, s := range staged {
		if s != nil {
			known = append(known, *s)
		}
	}
	// `commit <paths>` records only those paths' worktree content unless `--include`.
	if len(paths) > 0 && !include {
		return cmCheck{directory: directory, sources: []cmSource{{worktree: true, pathspecs: paths}}}, true
	}
	var sources []cmSource
	if len(paths) > 0 {
		sources = append(sources, cmSource{worktree: true, pathspecs: paths})
	}
	if all { // `-a` records the worktree of every tracked file, replacing the index
		sources = append(sources, cmSource{worktree: true})
	} else {
		sources = append(sources, cmSource{})
	}
	return cmCheck{directory: directory, sources: sources, staged: known}, true
}

func cmIsCandidate(text string) bool {
	return len(text) >= 2 && strings.IndexByte("<=>", text[0]) >= 0 && text[1] == text[0]
}

// addedMarkerLines returns added lines that could be markers from a `-U0` diff of ONE file.
func addedMarkerLines(diff string) []cmLine {
	var lines []cmLine
	line, inHunk := 0, false
	for _, raw := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(raw, "@@ "):
			line = 0
			if m := cmHunkRE.FindStringSubmatch(raw); m != nil {
				line, _ = strconv.Atoi(m[1])
			}
			inHunk = true
		case inHunk && strings.HasPrefix(raw, "+"):
			text := strings.TrimSuffix(raw[1:], "\r")
			if cmIsCandidate(text) {
				lines = append(lines, cmLine{line, text})
			}
			line++
		}
	}
	return lines
}

// conflictMarkerFindings returns `path:line` of each opening marker in files that
// add an opening and a closing marker of their size.
func conflictMarkerFindings(added []cmFile, sizes map[string]int) []string {
	var findings []string
	for _, f := range added {
		size := 7
		if s, ok := sizes[f.path]; ok {
			size = s
		}
		open, closing := strings.Repeat("<", size)+" ", strings.Repeat(">", size)+" "
		hasClose := false
		for _, l := range f.lines {
			hasClose = hasClose || strings.HasPrefix(l.text, closing)
		}
		if !hasClose {
			continue
		}
		for _, l := range f.lines {
			if strings.HasPrefix(l.text, open) {
				findings = append(findings, fmt.Sprintf("%s:%d", f.path, l.line))
			}
		}
	}
	return findings
}

// cmGit runs git under the shared deadline; ok is false on any error or timeout.
type cmGit struct{ ctx context.Context }

func (g cmGit) run(dir string, args ...string) (string, bool) {
	cmd := exec.CommandContext(g.ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = cmGitEnv()
	out, err := cmd.Output()
	return string(out), err == nil
}

// cmGitEnv drops ambient variables that would redirect git away from the directory.
func cmGitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_PREFIX":
			continue
		}
		env = append(env, kv)
	}
	return env
}

func cmNulList(out string) []string {
	var list []string
	for _, s := range strings.Split(out, "\x00") {
		if s != "" {
			list = append(list, s)
		}
	}
	return list
}

// cmMarkerSizes reads git's `conflict-marker-size` attribute, the escape for files that keep markers on purpose.
func cmMarkerSizes(g cmGit, top string, paths []string) (map[string]int, bool) {
	out, ok := g.run(top, append([]string{"check-attr", "-z", "conflict-marker-size", "--"}, paths...)...)
	if !ok {
		return nil, false
	}
	fields := strings.Split(out, "\x00")
	sizes := map[string]int{}
	for at := 0; at+2 < len(fields); at += 3 {
		if n, err := strconv.Atoi(fields[at+2]); err == nil && n > 0 {
			sizes[fields[at]] = n
		}
	}
	return sizes, true
}

func cmUntrackedLines(top, path string) []cmLine {
	file := filepath.Join(top, path)
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() > cmMaxUntracked {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil || strings.IndexByte(string(data[:min(len(data), 8000)]), 0) >= 0 {
		return nil
	}
	var lines []cmLine
	for at, text := range strings.Split(string(data), "\n") {
		if text = strings.TrimSuffix(text, "\r"); cmIsCandidate(text) {
			lines = append(lines, cmLine{at + 1, text})
		}
	}
	return lines
}

// cmAddedBy returns the marker candidates the source adds against base, by root-relative path.
func cmAddedBy(g cmGit, c cmCheck, top string, s cmSource, base string) ([]cmFile, bool) {
	var added []cmFile
	var cached []string
	if !s.worktree {
		cached = []string{"--cached"}
	}
	var pathspecs []string
	if s.worktree {
		pathspecs = s.pathspecs
	}
	// NUL-separated names cannot be confused by spaces, quotes or non-ASCII; each file is then diffed by its exact path.
	args := append(append(append([]string{}, cmDiff...), "--name-only", "-z", cmCandidate), cached...)
	names, ok := g.run(c.directory, append(append(args, base, "--"), pathspecs...)...)
	if !ok {
		return nil, false
	}
	for _, path := range cmNulList(names)[:min(len(cmNulList(names)), cmMaxFiles)] {
		dargs := append(append([]string{"--literal-pathspecs"}, cmDiff...), "-U0")
		diff, ok := g.run(top, append(append(dargs, cached...), base, "--", path)...)
		if !ok {
			return nil, false
		}
		if lines := addedMarkerLines(diff); len(lines) > 0 {
			added = append(added, cmFile{path, lines})
		}
	}
	if s.worktree && s.untracked {
		oargs := []string{"ls-files", "-z", "--full-name", "--others"}
		if !s.force {
			oargs = append(oargs, "--exclude-standard")
		}
		others, ok := g.run(c.directory, append(append(oargs, "--"), pathspecs...)...)
		if !ok {
			return nil, false
		}
		list := cmNulList(others)
		for _, path := range list[:min(len(list), cmMaxFiles)] {
			if lines := cmUntrackedLines(top, path); len(lines) > 0 {
				added = append(added, cmFile{path, lines})
			}
		}
	}
	return added, true
}

// cmCovered returns the root-relative paths a staging covers; all is true when it covers everything tracked.
func cmCovered(g cmGit, c cmCheck, s cmStaging) (set []string, all, ok bool) {
	if len(s.pathspecs) == 0 {
		return nil, s.tracked, true
	}
	tracked, ok := g.run(c.directory, append([]string{"ls-files", "-z", "--full-name", "--"}, s.pathspecs...)...)
	return cmNulList(tracked), false, ok
}

func cmVerified(g cmGit, top, ref string) string {
	out, ok := g.run(top, "rev-parse", "-q", "--verify", ref+"^{commit}")
	if !ok {
		return ""
	}
	return strings.TrimSpace(out)
}

// cmFindingsFor returns the findings for one check; ok is false when git cannot say.
func cmFindingsFor(g cmGit, c cmCheck) ([]string, bool) {
	out, ok := g.run(c.directory, "rev-parse", "--show-toplevel")
	top := strings.TrimSpace(out)
	if !ok || top == "" {
		return nil, false
	}
	head := cmVerified(g, top, "HEAD")
	if head == "" {
		head = cmEmptyTree
	}
	second := ""
	for _, ref := range cmSecondSides {
		if second = cmVerified(g, top, ref); second != "" {
			break
		}
	}
	sources := append([]cmSource{}, c.sources...)
	excluded, excludedAll := map[string]bool{}, false
	for _, s := range c.staged {
		if !s.tracked {
			continue
		}
		sources = append(sources, cmSource{worktree: true, pathspecs: s.pathspecs, untracked: s.untracked, force: s.force})
		set, all, ok := cmCovered(g, c, s)
		if !ok {
			return nil, false
		}
		if all || excludedAll {
			excludedAll = true
		} else {
			for _, p := range set {
				excluded[p] = true
			}
		}
	}
	var findings []string
	seen := map[string]bool{}
	for _, s := range sources {
		replaced := map[string]bool{}
		if !s.worktree { // a staged path that `add` replaces is recorded from the worktree, not the index
			if excludedAll {
				continue
			}
			replaced = excluded
		}
		added, ok := cmAddedBy(g, c, top, s, head)
		if !ok {
			return nil, false
		}
		kept := added[:0]
		for _, f := range added {
			if !replaced[f.path] {
				kept = append(kept, f)
			}
		}
		if len(kept) == 0 {
			continue
		}
		paths := make([]string, len(kept))
		for i, f := range kept {
			paths[i] = f.path
		}
		sizes, ok := cmMarkerSizes(g, top, paths)
		if !ok {
			return nil, false
		}
		found := conflictMarkerFindings(kept, sizes)
		if len(found) > 0 && second != "" {
			// During a merge or pick, content that came whole from the other side is not this commit's addition.
			other, ok := cmAddedBy(g, c, top, s, second)
			if !ok {
				return nil, false
			}
			keys := map[string]bool{}
			for _, f := range other {
				for _, l := range f.lines {
					keys[fmt.Sprintf("%s:%d", f.path, l.line)] = true
				}
			}
			filtered := found[:0]
			for _, f := range found {
				if keys[f] {
					filtered = append(filtered, f)
				}
			}
			found = filtered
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

var cmControlRE = regexp.MustCompile("[\x00-\x1f\x7f]")

func cmPrintable(s string) string {
	return cmControlRE.ReplaceAllStringFunc(s, func(c string) string { return fmt.Sprintf(`\x%02x`, c[0]) })
}

// checkDeliveryConflictMarkers returns the refusal reason for a commit that adds
// conflict markers, or "" to let it run (including every guard error).
func checkDeliveryConflictMarkers(cwd, command string) string {
	ctx, cancel := context.WithTimeout(context.Background(), cmBudget)
	defer cancel()
	g := cmGit{ctx}
	for _, c := range conflictMarkerChecks(command, cwd) {
		findings, ok := cmFindingsFor(g, c)
		if !ok {
			return ""
		}
		if len(findings) == 0 {
			continue
		}
		shown := make([]string, 0, cmShown)
		for _, f := range findings[:min(len(findings), cmShown)] {
			shown = append(shown, cmPrintable(f))
		}
		list := strings.Join(shown, ", ")
		if len(findings) > cmShown {
			list += fmt.Sprintf(", and %d more", len(findings)-cmShown)
		}
		return "Conflict markers: this commit would add unresolved conflict markers (<<<<<<< ... >>>>>>>) at " + list + ". This command was not run. Resolve the markers and stage the result, then retry. A file that holds markers on purpose is exempted by a `conflict-marker-size` attribute in `.gitattributes`."
	}
	return ""
}
