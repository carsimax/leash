package guard

import (
	"regexp"
	"strings"
)

// Port of gentle-shell lib/destructive-command-guard.ts plus the code-level
// dgCatastrophic decision of evaluateGuardedCommand and the child-safety rule.
// Recognizable dgExecutable forms only: no expansion, script loading or remote
// inspection, so this is not a shell/SQL interpreter or a sandbox. Offsets are
// byte offsets (gentle-shell uses UTF-16 units); they only locate triggers.
//
// shortcut: dgHeredoc delimiters are matched whole, never as a shorter prefix the
// way JS regex backtracking could; upgrade if a bypass is reported.

type destructionKind string

const (
	kindDatabase   destructionKind = "database"
	kindFilesystem destructionKind = "filesystem"
	kindGit        destructionKind = "git"
)

type destructiveMatch struct {
	Kind         destructionKind
	TriggerIndex int
	HardDeny     bool
	// RemovalTargets are the literal targets of a direct, top-level, unwrapped
	// and unquoted recursive `rm` that runs before every other segment; nil otherwise.
	RemovalTargets []string
}

type dgToken struct {
	value, raw string
	operator   bool
	index      int
}

type dgRng [2]int

var (
	dgSeparators         = map[string]bool{";": true, "&&": true, "||": true, "|": true, "&": true, "\n": true, "(": true, ")": true}
	sequentialSeparators = map[string]bool{"": true, ";": true, "&&": true, "||": true, "\n": true}

	dgTokenRE    = regexp.MustCompile(`(?:"(?:\\[^\n\r]|[^"\\])*"|'[^']*'|\\[^\n\r]|[^\s;&|()'"\\])+|&&|\|\||[;&|()\n]`)
	unquoteRE    = regexp.MustCompile(`"((?:\\[^\n\r]|[^"\\])*)"|'([^']*)'|\\([^\n\r])`)
	dblEscapeRE  = regexp.MustCompile(`\\(["\\$` + "`" + `\n])`)
	heredocHead  = regexp.MustCompile(`<<-?\s*(['"]?)([A-Za-z_]\w*)(['"]?)[^\n]*\n`)
	dgAssignRE   = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*=`)
	simpleSubRE  = regexp.MustCompile(`\$\(([^()'"` + "`" + `$\\]*)\)`)
	procSubRE    = regexp.MustCompile("`|[<>]\\(")
	shellFlagRE  = regexp.MustCompile(`^-[a-z]*c[a-z]*$`)
	recursiveRE  = regexp.MustCompile(`^-[^-]*[rR]`)
	rootTargetRE = regexp.MustCompile(`^(?:/(?:\*+)?$|\.{1,2}/?$|~(?:/|$)|\$\{?HOME\}?(?:/|$))`)
	forceRE      = regexp.MustCompile(`^--force(?:-with-lease|=|$)|^-[^-]*f`)
	shortDeleteD = regexp.MustCompile(`^-[^-]*D`)
	shortDeleted = regexp.MustCompile(`^-[^-]*d`)
	sqlMaskRE    = regexp.MustCompile("--[^\n]*|/\\*[\\s\\S]*?\\*/|'(?:''|[^'])*'|\"(?:\"\"|[^\"])*\"|`(?:``|[^`])*`|\\[(?:\\]\\]|[^\\]])*\\]")
	sqlDropRE    = regexp.MustCompile(`(?i)^\s*(?:DROP\s+(?:TABLE|DATABASE|SCHEMA|INDEX|VIEW)\b|TRUNCATE\s+(?:TABLE\s+)?\S)`)
	sqlDeleteRE  = regexp.MustCompile(`(?i)^\s*DELETE\s+FROM\s+\S`)
	sqlWhereRE   = regexp.MustCompile(`(?i)\bWHERE\b`)
	sqlTrivialRE = regexp.MustCompile(`(?i)\bWHERE\s+(?:1\s*=\s*1|TRUE)\s*$`)
	cmdPrefixRE  = regexp.MustCompile(`^(?:--command|--execute)=`)
	pctSRE       = regexp.MustCompile(`^%s\s*`)
	backtickEsc  = regexp.MustCompile("\\\\([\\\\$`])")
)

type dgHeredoc struct{ start, bodyStart, delimStart, end int }

// dgFindHeredocs returns the literal, named heredocs of command (start is the `<<`).
func dgFindHeredocs(command string) []dgHeredoc {
	var out []dgHeredoc
	for pos := 0; pos < len(command); {
		m := heredocHead.FindStringSubmatchIndex(command[pos:])
		if m == nil {
			break
		}
		start := pos + m[0]
		quote, name, closing := command[pos+m[2]:pos+m[3]], command[pos+m[4]:pos+m[5]], command[pos+m[6]:pos+m[7]]
		bodyStart := pos + m[1]
		if quote == "" || closing == quote {
			needle := "\n" + name
			for from := bodyStart; ; {
				i := strings.Index(command[from:], needle)
				if i < 0 {
					break
				}
				at := from + i
				if end := at + len(needle); end == len(command) || command[end] == '\n' {
					out = append(out, dgHeredoc{start, bodyStart, at, end})
					pos = end
					goto next
				}
				from = at + 1
			}
		}
		pos = start + 1
	next:
	}
	return out
}

// dgBlankHeredocs blanks dgHeredoc bodies (data, not shell segments), keeping offsets.
func dgBlankHeredocs(command string) string {
	hs := dgFindHeredocs(command)
	if len(hs) == 0 {
		return command
	}
	var b strings.Builder
	last := 0
	for _, h := range hs {
		b.WriteString(command[last:h.bodyStart])
		b.WriteString(strings.Repeat(" ", h.end-h.bodyStart))
		last = h.end
	}
	b.WriteString(command[last:])
	return b.String()
}

// dgTokenize keeps quoted arguments intact so harmless prose is never a command.
func dgTokenize(command string, blank bool) []dgToken {
	if blank {
		command = dgBlankHeredocs(command)
	}
	var tokens []dgToken
	for _, m := range dgTokenRE.FindAllStringIndex(command, -1) {
		raw := command[m[0]:m[1]]
		value := unquoteRE.ReplaceAllStringFunc(raw, func(r string) string {
			sm := unquoteRE.FindStringSubmatchIndex(r)
			switch {
			case sm[2] >= 0:
				return dblEscapeRE.ReplaceAllStringFunc(r[sm[2]:sm[3]], func(e string) string {
					if e[1] == '\n' {
						return ""
					}
					return e[1:]
				})
			case sm[4] >= 0:
				return r[sm[4]:sm[5]]
			default:
				return r[sm[6]:sm[7]]
			}
		})
		tokens = append(tokens, dgToken{value, raw, dgSeparators[raw], m[0]})
	}
	return tokens
}

func dgExecutable(value string) string { return value[strings.LastIndex(value, "/")+1:] }

var (
	wrapperValueOptions = map[string][]string{
		"env":     {"-u", "--unset", "-C", "--chdir"},
		"sudo":    {"-u", "-g", "-h", "-p", "-C", "-D", "--user", "--group", "--host", "--prompt", "--chdir"},
		"timeout": {"-s", "--signal", "-k", "--kill-after"},
		"xargs":   {"-n", "-I", "-P", "--max-args", "--replace", "--max-procs"},
	}
	dgWrappers    = []string{"env", "sudo", "command", "exec", "nohup", "timeout", "xargs"}
	reservedWords = map[string]bool{"then": true, "else": true, "elif": true, "do": true, "{": true, "!": true, "if": true, "while": true, "until": true}
)

func dgContains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// dgHeadCursor is the index of the dgExecutable dgToken after reserved words,
// assignments and familiar dgWrappers.
func dgHeadCursor(segment []dgToken) int {
	cursor := 0
	for cursor < len(segment) && segment[cursor].raw == segment[cursor].value && reservedWords[segment[cursor].value] {
		cursor++
	}
	for cursor < len(segment) {
		if dgAssignRE.MatchString(segment[cursor].value) {
			cursor++
			continue
		}
		name := dgExecutable(segment[cursor].value)
		if !dgContains(dgWrappers, name) {
			break
		}
		cursor++
		for cursor < len(segment) && strings.HasPrefix(segment[cursor].value, "-") {
			flag := segment[cursor].value
			cursor++
			if flag == "--" {
				break
			}
			if dgContains(wrapperValueOptions[name], flag) {
				cursor++
			}
		}
		if name == "timeout" {
			cursor++
		}
	}
	return cursor
}

func dgSetOf(words ...string) map[string]bool {
	m := map[string]bool{}
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Commands whose arguments are searched, printed or viewed text, never
// executed (`sed` is absent on purpose: GNU sed executes scripts).
var (
	dataCommands = dgSetOf("grep", "egrep", "fgrep", "rg", "ag", "ack", "echo", "printf", "cat", "head", "tail", "less", "more",
		"wc", "sort", "uniq", "cut", "tr", "jq", "diff", "ls", "file", "stat")
	inertCommands = dgSetOf("cd", "pwd", "true", "false", "test", "[", "mkdir", "touch")
	readOnlyGit   = dgSetOf("status", "log", "diff", "show", "rev-parse", "rev-list", "ls-files", "describe")
	literalGit    = dgSetOf("push", "rebase")
	readOnlyGh    = map[string][]string{"pr": {"view", "list", "checks", "diff", "status"}, "issue": {"view", "list", "status"}, "run": {"view", "list"}}
)

// readOnlyVcsSegment: a top-level, literal `git`/`gh` command that reads only
// (or a literal push/rebase judged on its own), so it cannot turn a sibling
// data argument into an action.
func readOnlyVcsSegment(segment []dgToken, cursor int, pipedInto, literal bool) bool {
	if pipedInto || !literal || cursor != 0 {
		return false
	}
	name := segment[0].value
	if name != "git" && name != "gh" {
		return false
	}
	for _, t := range segment {
		if t.value != t.raw {
			return false
		}
	}
	if name == "gh" {
		if len(segment) < 3 {
			return false
		}
		return dgContains(readOnlyGh[segment[1].value], segment[2].value)
	}
	i := 1
	for i < len(segment) {
		if segment[i].value == "--no-pager" {
			i++
		} else if segment[i].value == "-C" && i+1 < len(segment) {
			i += 2
		} else {
			break
		}
	}
	if i >= len(segment) {
		return false
	}
	return readOnlyGit[segment[i].value] || literalGit[segment[i].value]
}

// maskDataSubstitutions replaces each simple `$(...)` whose body is only data
// and inert commands with same-length placeholders. ok is false when any
// substitution is not provably data, or a dgHeredoc could expand one.
func maskDataSubstitutions(command string) (masked string, ranges []dgRng, ok bool) {
	if !strings.Contains(command, "$(") {
		return command, nil, true
	}
	if strings.Contains(command, "<<") {
		return "", nil, false
	}
	opaque := false
	var b strings.Builder
	last := 0
	for _, m := range simpleSubRE.FindAllStringSubmatchIndex(command, -1) {
		b.WriteString(command[last:m[0]])
		inner, innerOK := dataRanges(command[m[2]:m[3]], true)
		if !innerOK {
			opaque = true
		}
		for _, r := range inner {
			ranges = append(ranges, dgRng{m[0] + 2 + r[0], m[0] + 2 + r[1]})
		}
		b.WriteString(strings.Repeat("_", m[1]-m[0]))
		last = m[1]
	}
	b.WriteString(command[last:])
	masked = b.String()
	if opaque || strings.Contains(masked, "$(") {
		return "", nil, false
	}
	return masked, ranges, true
}

// dataArgumentRanges are the byte ranges that are plain arguments of a known
// data command. A hard-denied pattern matching only inside them is prose.
// Opaque commands (non-data substitutions, process substitution, backticks, an
// interpreter anywhere, unaccountable quoting) yield no ranges.
func dataArgumentRanges(command string) []dgRng {
	r, ok := dataRanges(command, false)
	if !ok {
		return nil
	}
	return r
}

func dgIsSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

func dataRanges(original string, nested bool) ([]dgRng, bool) {
	command, ranges, ok := maskDataSubstitutions(original)
	if !ok || procSubRE.MatchString(command) {
		return nil, false
	}
	// A dgHeredoc counts only when its `<<` starts an unquoted dgToken of the raw command.
	rawStarts := map[int]bool{}
	for _, t := range dgTokenize(command, false) {
		if strings.HasPrefix(t.raw, "<<") {
			rawStarts[t.index] = true
		}
	}
	heredocs := dgFindHeredocs(command)
	for _, h := range heredocs {
		if !rawStarts[h.start] {
			return nil, false
		}
	}
	blanked := dgBlankHeredocs(command)
	tokens := dgTokenize(command, true)
	covered := make([]bool, len(blanked))
	for _, t := range tokens {
		for i := t.index; i < t.index+len(t.raw); i++ {
			covered[i] = true
		}
	}
	for i := 0; i < len(blanked); i++ {
		if !covered[i] && !dgIsSpace(blanked[i]) {
			return nil, false
		}
	}
	start := 0
	for end := 0; end <= len(tokens); end++ {
		if end < len(tokens) && !tokens[end].operator {
			continue
		}
		segment := tokens[start:end]
		segStart := start
		start = end + 1
		if len(segment) == 0 {
			continue
		}
		// Only plain assignments, optionally after a flagless `env`, may precede the head.
		cursor := 0
		if segment[0].value == "env" {
			cursor++
		}
		for cursor < len(segment) && dgAssignRE.MatchString(segment[cursor].value) {
			cursor++
		}
		if cursor >= len(segment) {
			if cursor > 0 && segment[0].value != "env" {
				continue // plain assignments only run no command
			}
			return nil, false
		}
		head := segment[cursor]
		if head.value != head.raw {
			return nil, false
		}
		if inertCommands[head.value] {
			continue
		}
		if !dataCommands[head.value] {
			pipedInto := false
			for back := segStart - 1; back >= 0 && tokens[back].operator; back-- {
				pipedInto = pipedInto || tokens[back].raw == "|"
			}
			last := segment[len(segment)-1]
			literal := !strings.Contains(original[segment[0].index:last.index+len(last.raw)], "$")
			if !nested && readOnlyVcsSegment(segment, cursor, pipedInto, literal) {
				continue
			}
			return nil, false
		}
		to := len(command)
		if end < len(tokens) {
			to = tokens[end].index
		}
		ranges = append(ranges, dgRng{head.index + len(head.raw), to})
	}
	// A dgHeredoc body belongs to the segment of its `<<` header.
	for _, h := range heredocs {
		for _, r := range ranges {
			if h.start >= r[0] && h.start < r[1] {
				ranges = append(ranges, dgRng{h.bodyStart, h.end})
				break
			}
		}
	}
	return ranges, true
}

func sqlDestroys(sql string) bool {
	// Mask quoted identifiers as non-keyword atoms; drop comments and strings.
	code := sqlMaskRE.ReplaceAllStringFunc(sql, func(raw string) string {
		if raw[0] == '"' || raw[0] == '`' || raw[0] == '[' {
			return "identifier"
		}
		return " "
	})
	for _, st := range strings.Split(code, ";") {
		if sqlDropRE.MatchString(st) {
			return true
		}
		if !sqlDeleteRE.MatchString(st) {
			continue
		}
		if !sqlWhereRE.MatchString(st) || sqlTrivialRE.MatchString(strings.TrimSpace(st)) {
			return true
		}
	}
	return false
}

// removalTargets are the operands of a plain `rm`, or nil when any argument is
// quoted, escaped or disables root protection.
func removalTargets(args []dgToken) []string {
	var targets []string
	options := true
	for _, a := range args {
		if a.raw != a.value || a.value == "--no-preserve-root" {
			return nil
		}
		if options && a.value == "--" {
			options = false
		} else if options && strings.HasPrefix(a.value, "-") {
			continue
		} else {
			targets = append(targets, a.value)
		}
	}
	return targets
}

type dgBacktick struct {
	body  string
	index int
}

// backtickBodies are the bodies of dgBacktick substitutions outside single
// quotes, with the escapes backticks remove. Unterminated ones yield nothing.
func backtickBodies(command string) []dgBacktick {
	var out []dgBacktick
	text := dgBlankHeredocs(command)
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case c == '\\':
			i++
		case c == '\'' && quote == 0:
			quote = '\''
		case c == '"':
			if quote == '"' {
				quote = 0
			} else {
				quote = '"'
			}
		case c == '`':
			end := i + 1
			for end < len(text) && text[end] != '`' {
				if text[end] == '\\' {
					end += 2
				} else {
					end++
				}
			}
			if end >= len(text) {
				return out
			}
			out = append(out, dgBacktick{backtickEsc.ReplaceAllString(text[i+1:end], "$1"), i})
			i = end
		}
	}
	return out
}

func recognizeDestructiveCommands(command string, depth int) []destructiveMatch {
	if depth > 4 {
		return nil
	}
	tokens := dgTokenize(command, true)
	var matches []destructiveMatch
	var previous []dgToken
	previousSeparator := ""
	leadingRemovals := depth == 0 // every earlier segment was a leading literal recursive `rm`
	retrigger := func(nested []destructiveMatch, at int) {
		for _, m := range nested {
			m.TriggerIndex = at
			matches = append(matches, m)
		}
	}
	start := 0
	for end := 0; end <= len(tokens); end++ {
		if end < len(tokens) && !tokens[end].operator {
			continue
		}
		segment := tokens[start:end]
		cursor := dgHeadCursor(segment)
		var head dgToken
		if cursor < len(segment) {
			head = segment[cursor]
		}
		name := dgExecutable(head.value)
		var args []string
		for i := cursor + 1; i < len(segment); i++ {
			args = append(args, segment[i].value)
		}
		sepRaw := ""
		if end < len(tokens) {
			sepRaw = tokens[end].raw
		}
		add := func(kind destructionKind, hard bool) {
			matches = append(matches, destructiveMatch{Kind: kind, HardDeny: hard, TriggerIndex: head.index})
		}
		if dgContains([]string{"sh", "bash", "zsh", "dash"}, name) {
			for i, a := range args {
				if shellFlagRE.MatchString(a) {
					if i+1 < len(args) && args[i+1] != "" {
						retrigger(recognizeDestructiveCommands(args[i+1], depth+1), head.index)
					}
					break
				}
			}
		}
		if name == "eval" {
			payload := args
			if len(args) > 0 && args[0] == "--" {
				payload = args[1:]
			}
			retrigger(recognizeDestructiveCommands(strings.Join(payload, " "), depth+1), head.index)
		}
		if dgContains([]string{"psql", "mysql", "mariadb", "sqlite3"}, name) {
			var payloads []string
			for _, a := range args {
				payloads = append(payloads, cmdPrefixRE.ReplaceAllString(a, ""))
			}
			rest := command[head.index:]
			firstLine := len(rest)
			if i := strings.IndexByte(rest, '\n'); i >= 0 {
				firstLine = i
			}
			for _, h := range dgFindHeredocs(rest) {
				if h.start < firstLine {
					payloads = append(payloads, rest[h.bodyStart:h.delimStart])
					break
				}
			}
			if previousSeparator == "|" && len(previous) > 0 && dgContains([]string{"echo", "printf"}, dgExecutable(previous[0].value)) {
				var vals []string
				for _, t := range previous[1:] {
					vals = append(vals, t.value)
				}
				payloads = append(payloads, pctSRE.ReplaceAllString(strings.Join(vals, " "), ""))
			}
			for _, p := range payloads {
				if sqlDestroys(p) {
					add(kindDatabase, false)
					break
				}
			}
		}
		recursive := false
		for _, a := range args {
			if recursiveRE.MatchString(a) || a == "--recursive" {
				recursive = true
			}
		}
		if name == "rm" && recursive {
			rootTarget := false
			for _, a := range args {
				rootTarget = rootTarget || rootTargetRE.MatchString(a)
			}
			add(kindFilesystem, rootTarget)
			var targets []string
			if leadingRemovals && sequentialSeparators[sepRaw] && cursor == 0 && head.raw == "rm" {
				targets = removalTargets(segment[1:])
			}
			if targets != nil {
				matches[len(matches)-1].RemovalTargets = targets
			} else {
				leadingRemovals = false
			}
		} else if len(segment) > 0 || sepRaw != "\n" {
			// Only blank lines may sit between leading removals.
			leadingRemovals = false
		}
		if name == "find" {
			if dgContains(args, "-delete") {
				add(kindFilesystem, false)
			}
			for ei := 0; ei < len(args); ei++ {
				if args[ei] != "-exec" && args[ei] != "-execdir" {
					continue
				}
				var invocation []dgToken
				if cursor+ei+2 <= len(segment) {
					invocation = segment[cursor+ei+2:]
				}
				term := -1
				for i, a := range invocation {
					if a.value == ";" || a.value == "+" {
						term = i
						break
					}
				}
				body := invocation
				if term >= 0 {
					body = invocation[:term]
				}
				raws := make([]string, len(body))
				for i, a := range body {
					raws[i] = a.raw
				}
				retrigger(recognizeDestructiveCommands(strings.Join(raws, " "), depth+1), head.index)
				if term < 0 {
					break
				}
				ei += term + 1
			}
		}
		if name == "git" {
			i := 0
			for i < len(args) && strings.HasPrefix(args[i], "-") {
				flag := args[i]
				i++
				if dgContains([]string{"-C", "-c", "--git-dir", "--work-tree", "--namespace"}, flag) {
					i++
				}
			}
			action := ""
			var flags []string
			if i < len(args) {
				action = args[i]
				flags = args[i+1:]
			}
			force := false
			for _, f := range flags {
				force = force || forceRE.MatchString(f)
			}
			has := func(re *regexp.Regexp) bool {
				for _, f := range flags {
					if re.MatchString(f) {
						return true
					}
				}
				return false
			}
			hard := (action == "reset" && dgContains(flags, "--hard")) || (action == "clean" && force) || (action == "push" && force)
			branchDelete := action == "branch" && (has(shortDeleteD) || (force && (dgContains(flags, "--delete") || has(shortDeleted))))
			if hard || branchDelete || dgContains([]string{"reset", "clean", "restore", "rebase"}, action) ||
				(action == "checkout" && (force || dgContains(flags, "--"))) ||
				(action == "stash" && len(flags) > 0 && (flags[0] == "drop" || flags[0] == "clear")) {
				add(kindGit, hard)
			}
		}
		previous = segment
		previousSeparator = ""
		if end < len(tokens) {
			previousSeparator = tokens[end].value
		}
		start = end + 1
	}
	// Backtick substitutions run like `$(...)`, also inside double quotes.
	for _, b := range backtickBodies(command) {
		retrigger(recognizeDestructiveCommands(b.body, depth+1), b.index)
	}
	return matches
}

const gitGlobalFlags = `(?:\s+--?\S+(?:\s+[^-\s]\S*)?)*\s+`

// deniedBashPatterns are gentle-shell's DENIED_BASH_PATTERNS. RE2 has no
// lookahead, so each is a core match plus conditions anchored at its end.
var deniedBashPatterns = []struct {
	core  *regexp.Regexp
	ahead []*regexp.Regexp
}{
	{regexp.MustCompile(`\brm\s+-rf\s+(?:/(?:\s|$)|~(?:/|\s|$)|[$]HOME(?:/|\s|$)|\.\.?(?:\s|$))`), nil},
	{regexp.MustCompile(`\bgit\s+reset\s+--hard\b`), nil},
	{regexp.MustCompile(`\bgit\s+clean\b`), []*regexp.Regexp{regexp.MustCompile(`^[^\n]*(?:-[^\n]*f|--force)`), regexp.MustCompile(`^[^\n]*(?:-[^\n]*d|--directories)`)}},
	{regexp.MustCompile(`\bgit` + gitGlobalFlags + `push\b`), []*regexp.Regexp{regexp.MustCompile(`^[^\r\n;&|]*\s--force(?:-with-lease)?\b`)}},
	{regexp.MustCompile(`\bgit` + gitGlobalFlags + `push\b`), []*regexp.Regexp{regexp.MustCompile(`^[^\r\n;&|]*\s-[^\s-]*f`)}},
	{regexp.MustCompile(`\bchmod\s+-R\s+777\b`), nil},
	{regexp.MustCompile(`\bchown\s+-R\b`), nil},
}

// dgCatastrophic reports the code-level denies that survive Super-YOLO: a
// hard-denied recognizer match, or a denied pattern outside data arguments.
func dgCatastrophic(command string) bool {
	for _, m := range recognizeDestructiveCommands(command, 0) {
		if m.HardDeny {
			return true
		}
	}
	ranges := dataArgumentRanges(command)
	for _, p := range deniedBashPatterns {
	candidates:
		for _, loc := range p.core.FindAllStringIndex(command, -1) {
			for _, a := range p.ahead {
				if !a.MatchString(command[loc[1]:]) {
					continue candidates
				}
			}
			for _, r := range ranges {
				if loc[0] >= r[0] && loc[0] < r[1] {
					continue candidates
				}
			}
			return true
		}
	}
	return false
}

const (
	dgReasonPrefix = "lsh safety policy blocked "
	dgReasonSuffix = " Ask the user for an explicit safer plan."
)

// checkDestructive: dgCatastrophic commands are denied; any other recognized
// destructive command asks in the primary session and is denied in a subagent.
func checkDestructive(in Input) Decision {
	command := shellCommand(in)
	if command == "" {
		return Decision{}
	}
	cat := dgCatastrophic(command)
	matches := recognizeDestructiveCommands(command, 0)
	if !cat && len(matches) == 0 {
		return Decision{}
	}
	if in.AgentID != "" {
		return Decision{Deny, dgReasonPrefix + "a recognized destructive command; children cannot authorize data loss." + dgReasonSuffix}
	}
	if cat {
		return Decision{Deny, dgReasonPrefix + "a catastrophic command (root or home removal, hard reset, force push or recursive permission change)." + dgReasonSuffix}
	}
	// Super-YOLO (leash's only mode): the primary session runs every other
	// destructive command without confirmation; only the sensitive-path rule asks.
	return Decision{}
}
