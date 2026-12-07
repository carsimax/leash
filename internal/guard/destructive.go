package guard

import (
	"regexp"
	"strings"
)

type destructionKind string

const (
	kindDatabase   destructionKind = "database"
	kindFilesystem destructionKind = "filesystem"
	kindGit        destructionKind = "git"
)

// destructiveMatch is one recognized destructive command.
type destructiveMatch struct {
	Kind           destructionKind
	TriggerIndex   int
	HardDeny       bool
	RemovalTargets []string
}

// dgToken is one shell word or operator. index is the byte offset of raw.
type dgToken struct {
	value, raw string
	operator   bool
	index      int
}

// dgRng is a [start, end) byte range.
type dgRng [2]int

type dgHeredoc struct{ start, bodyStart, delimStart, end int }

type dgBacktick struct {
	body  string
	index int
}

const (
	dgReasonPrefix = "lsh safety policy blocked "
	dgReasonSuffix = " Ask the user for an explicit safer plan."
)

var (
	dgTokenRE    = regexp.MustCompile(`(?:"(?:\\[^\n\r]|[^"\\])*"|'[^']*'|\\[^\n\r]|[^\s;&|()'"\\])+|&&|\|\||[;&|()\n]`)
	unquoteRE    = regexp.MustCompile(`"((?:\\[^\n\r]|[^"\\])*)"|'([^']*)'|\\([^\n\r])`)
	dblEscapeRE  = regexp.MustCompile("\\\\([\"\\\\$`\\n])")
	heredocHead  = regexp.MustCompile(`<<-?\s*(['"]?)([A-Za-z_]\w*)(['"]?)[^\n]*\n`)
	dgAssignRE   = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*=`)
	simpleSubRE  = regexp.MustCompile("\\$\\(([^()'\"`$\\\\]*)\\)")
	procSubRE    = regexp.MustCompile("`|[<>]\\(")
	shellFlagRE  = regexp.MustCompile(`^-[a-z]*c[a-z]*$`)
	recursiveRE  = regexp.MustCompile(`^-[^-]*[rR]`)
	rootTargetRE = regexp.MustCompile(`^(?:/(?:\*+)?$|\.{1,2}/?$|~(?:/|$)|\$\{?HOME\}?(?:/|$))`)
	forceRE      = regexp.MustCompile(`^--force(?:-with-lease|=|$)|^-[^-]*f`)
	shortDeleteD = regexp.MustCompile(`^-[^-]*D`)
	shortDeleted = regexp.MustCompile(`^-[^-]*d`)
	sqlMaskRE    = regexp.MustCompile("--[^\\n]*|/\\*[\\s\\S]*?\\*/|'(?:''|[^'])*'|\"(?:\"\"|[^\"])*\"|`(?:``|[^`])*`|\\[(?:\\]\\]|[^\\]])*\\]")
	sqlDropRE    = regexp.MustCompile(`(?i)^\s*(?:DROP\s+(?:TABLE|DATABASE|SCHEMA|INDEX|VIEW)\b|TRUNCATE\s+(?:TABLE\s+)?\S)`)
	sqlDeleteRE  = regexp.MustCompile(`(?i)^\s*DELETE\s+FROM\s+\S`)
	sqlWhereRE   = regexp.MustCompile(`(?i)\bWHERE\b`)
	sqlTrivialRE = regexp.MustCompile(`(?i)\bWHERE\s+(?:1\s*=\s*1|TRUE)\s*$`)
	cmdPrefixRE  = regexp.MustCompile(`^(?:--command|--execute)=`)
	pctSRE       = regexp.MustCompile(`^%s\s*`)
	backtickEsc  = regexp.MustCompile("\\\\([\\\\$`])")
)

const gitGlobalFlags = `(?:\s+--?\S+(?:\s+[^-\s]\S*)?)*\s+`

// deniedBashPatterns are matched on the raw command. Each condition must
// match the text that follows the core match.
var deniedBashPatterns = []struct {
	core       *regexp.Regexp
	conditions []*regexp.Regexp
}{
	{core: regexp.MustCompile(`\brm\s+-rf\s+(?:/(?:\s|$)|~(?:/|\s|$)|[$]HOME(?:/|\s|$)|\.\.?(?:\s|$))`)},
	{core: regexp.MustCompile(`\bgit\s+reset\s+--hard\b`)},
	{core: regexp.MustCompile(`\bgit\s+clean\b`), conditions: []*regexp.Regexp{
		regexp.MustCompile(`^[^\n]*(?:-[^\n]*f|--force)`),
		regexp.MustCompile(`^[^\n]*(?:-[^\n]*d|--directories)`),
	}},
	{core: regexp.MustCompile(`\bgit` + gitGlobalFlags + `push\b`), conditions: []*regexp.Regexp{
		regexp.MustCompile(`^[^\r\n;&|]*\s--force(?:-with-lease)?\b`),
	}},
	{core: regexp.MustCompile(`\bgit` + gitGlobalFlags + `push\b`), conditions: []*regexp.Regexp{
		regexp.MustCompile(`^[^\r\n;&|]*\s-[^\s-]*f`),
	}},
	{core: regexp.MustCompile(`\bchmod\s+-R\s+777\b`)},
	{core: regexp.MustCompile(`\bchown\s+-R\b`)},
}

var (
	g1ReservedWords = setOf("then", "else", "elif", "do", "{", "!", "if", "while", "until")
	g1Wrappers      = setOf("env", "sudo", "command", "exec", "nohup", "timeout", "xargs")
	g1WrapperValue  = map[string]map[string]bool{
		"env":     setOf("-u", "--unset", "-C", "--chdir"),
		"sudo":    setOf("-u", "-g", "-h", "-p", "-C", "-D", "--user", "--group", "--host", "--prompt", "--chdir"),
		"timeout": setOf("-s", "--signal", "-k", "--kill-after"),
		"xargs":   setOf("-n", "-I", "-P", "--max-args", "--replace", "--max-procs"),
	}
	g1Shells        = setOf("sh", "bash", "zsh", "dash")
	g1SQLClients    = setOf("psql", "mysql", "mariadb", "sqlite3")
	g1Operators     = setOf(";", "&&", "||", "|", "&", "\n", "(", ")")
	g1LeadingSeps   = setOf("", ";", "&&", "||", "\n")
	g1GitValueOpts  = setOf("-C", "-c", "--git-dir", "--work-tree", "--namespace")
	g1GitPlainActs  = setOf("reset", "clean", "restore", "rebase")
	g1DataSkipHeads = setOf("cd", "pwd", "true", "false", "test", "[", "mkdir", "touch")
	g1DataHeads     = setOf("grep", "egrep", "fgrep", "rg", "ag", "ack", "echo", "printf", "cat", "head", "tail",
		"less", "more", "wc", "sort", "uniq", "cut", "tr", "jq", "diff", "ls", "file", "stat")
	g1GitReadOnly = setOf("status", "log", "diff", "show", "rev-parse", "rev-list", "ls-files", "describe", "push", "rebase")
	g1GhReadOnly  = map[string]map[string]bool{
		"pr":    setOf("view", "list", "checks", "diff", "status"),
		"issue": setOf("view", "list", "status"),
		"run":   setOf("view", "list"),
	}
)

// dgFindHeredocs locates heredocs whose delimiter line closes them exactly.
func dgFindHeredocs(command string) []dgHeredoc {
	var out []dgHeredoc
	pos := 0
	for pos <= len(command) {
		loc := heredocHead.FindStringSubmatchIndex(command[pos:])
		if loc == nil {
			break
		}
		start := pos + loc[0]
		bodyStart := pos + loc[1]
		open := command[pos+loc[2] : pos+loc[3]]
		name := command[pos+loc[4] : pos+loc[5]]
		closing := command[pos+loc[6] : pos+loc[7]]
		if open == "" || open == closing {
			if delim, ok := g1HeredocClose(command, bodyStart, name); ok {
				end := delim + 1 + len(name)
				out = append(out, dgHeredoc{start: start, bodyStart: bodyStart, delimStart: delim, end: end})
				pos = end
				continue
			}
		}
		pos = start + 1
	}
	return out
}

// g1HeredocClose finds "\n"+name at a line of its own, searching from from.
func g1HeredocClose(command string, from int, name string) (int, bool) {
	needle := "\n" + name
	k := from
	for k <= len(command) {
		idx := strings.Index(command[k:], needle)
		if idx < 0 {
			return 0, false
		}
		at := k + idx
		after := at + len(needle)
		if after == len(command) || command[after] == '\n' {
			return at, true
		}
		k = at + 1
	}
	return 0, false
}

// dgBlankHeredocs replaces heredoc bodies and delimiters with spaces.
func dgBlankHeredocs(command string) string {
	hs := dgFindHeredocs(command)
	if len(hs) == 0 {
		return command
	}
	b := []byte(command)
	for _, h := range hs {
		for i := h.bodyStart; i < h.end; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

func g1DgUnquote(raw string) string {
	locs := unquoteRE.FindAllStringSubmatchIndex(raw, -1)
	if locs == nil {
		return raw
	}
	var b strings.Builder
	last := 0
	for _, l := range locs {
		b.WriteString(raw[last:l[0]])
		switch {
		case l[2] >= 0:
			b.WriteString(dblEscapeRE.ReplaceAllStringFunc(raw[l[2]:l[3]], func(m string) string {
				if m[1] == '\n' {
					return ""
				}
				return m[1:]
			}))
		case l[4] >= 0:
			b.WriteString(raw[l[4]:l[5]])
		default:
			b.WriteString(raw[l[6]:l[7]])
		}
		last = l[1]
	}
	b.WriteString(raw[last:])
	return b.String()
}

func dgTokenize(command string, blank bool) []dgToken {
	if blank {
		command = dgBlankHeredocs(command)
	}
	var out []dgToken
	for _, loc := range dgTokenRE.FindAllStringIndex(command, -1) {
		raw := command[loc[0]:loc[1]]
		out = append(out, dgToken{value: g1DgUnquote(raw), raw: raw, operator: g1Operators[raw], index: loc[0]})
	}
	return out
}

func dgExecutable(value string) string {
	if i := strings.LastIndex(value, "/"); i >= 0 {
		return value[i+1:]
	}
	return value
}

// dgHeadCursor skips reserved words, assignments and wrapper commands and
// returns the index of the token that is actually executed.
func dgHeadCursor(segment []dgToken) int {
	i := 0
	for i < len(segment) && segment[i].raw == segment[i].value && g1ReservedWords[segment[i].value] {
		i++
	}
	for i < len(segment) {
		v := segment[i].value
		if dgAssignRE.MatchString(v) {
			i++
			continue
		}
		w := dgExecutable(v)
		if !g1Wrappers[w] {
			break
		}
		i++
		for i < len(segment) && strings.HasPrefix(segment[i].value, "-") {
			flag := segment[i].value
			i++
			if flag == "--" {
				break
			}
			if g1WrapperValue[w][flag] {
				i++
			}
		}
		if w == "timeout" {
			i++
		}
	}
	if i > len(segment) {
		i = len(segment)
	}
	return i
}

// g1Segment is the tokens between two operators plus the terminating
// operator token (nil at the end of the command).
type g1Segment struct {
	tokens []dgToken
	sep    *dgToken
}

func g1SplitSegments(toks []dgToken) []g1Segment {
	var out []g1Segment
	start := 0
	for i := 0; i <= len(toks); i++ {
		if i < len(toks) && !toks[i].operator {
			continue
		}
		seg := g1Segment{tokens: toks[start:i]}
		if i < len(toks) {
			seg.sep = &toks[i]
		}
		out = append(out, seg)
		start = i + 1
	}
	return out
}

func readOnlyVcsSegment(segment []dgToken, cursor int, pipedInto, literal bool) bool {
	if pipedInto || !literal || cursor != 0 || len(segment) == 0 {
		return false
	}
	for _, t := range segment {
		if t.raw != t.value {
			return false
		}
	}
	switch segment[0].value {
	case "gh":
		if len(segment) < 3 {
			return false
		}
		return g1GhReadOnly[segment[1].value][segment[2].value]
	case "git":
		i := 1
		for i < len(segment) {
			if segment[i].value == "--no-pager" {
				i++
				continue
			}
			if segment[i].value == "-C" && i+1 < len(segment) {
				i += 2
				continue
			}
			break
		}
		return i < len(segment) && g1GitReadOnly[segment[i].value]
	}
	return false
}

// maskDataSubstitutions replaces each simple `$(...)` by underscores and
// returns the data ranges found inside the substituted commands.
func maskDataSubstitutions(command string) (masked string, ranges []dgRng, ok bool) {
	if !strings.Contains(command, "$(") {
		return command, nil, true
	}
	if strings.Contains(command, "<<") {
		return "", nil, false
	}
	b := []byte(command)
	for _, loc := range simpleSubRE.FindAllStringSubmatchIndex(command, -1) {
		inner, innerOK := dataRanges(command[loc[2]:loc[3]], true)
		if !innerOK {
			return "", nil, false
		}
		shift := loc[0] + 2
		for _, r := range inner {
			ranges = append(ranges, dgRng{r[0] + shift, r[1] + shift})
		}
		for i := loc[0]; i < loc[1]; i++ {
			b[i] = '_'
		}
	}
	masked = string(b)
	if strings.Contains(masked, "$(") {
		return "", nil, false
	}
	return masked, ranges, true
}

func dataArgumentRanges(command string) []dgRng {
	r, ok := dataRanges(command, false)
	if !ok {
		return nil
	}
	return r
}

func g1IsBlank(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	}
	return false
}

// dataRanges returns the byte ranges of a command that are plain data
// arguments of known read-only commands. ok is false whenever the command has
// a shape the analysis cannot see through.
func dataRanges(original string, nested bool) ([]dgRng, bool) {
	masked, ranges, ok := maskDataSubstitutions(original)
	if !ok {
		return nil, false
	}
	if procSubRE.MatchString(masked) {
		return nil, false
	}
	starts := map[int]bool{}
	for _, t := range dgTokenize(masked, false) {
		starts[t.index] = true
	}
	heredocs := dgFindHeredocs(masked)
	for _, h := range heredocs {
		if !starts[h.start] {
			return nil, false
		}
	}
	blanked := dgBlankHeredocs(masked)
	toks := dgTokenize(masked, true)
	covered := make([]bool, len(blanked))
	for _, t := range toks {
		for i := t.index; i < t.index+len(t.raw); i++ {
			covered[i] = true
		}
	}
	for i := 0; i < len(blanked); i++ {
		if !covered[i] && !g1IsBlank(blanked[i]) {
			return nil, false
		}
	}

	var data []dgRng
	piped := false
	for _, seg := range g1SplitSegments(toks) {
		if len(seg.tokens) > 0 {
			pipedInto := piped
			piped = false
			end := len(masked)
			if seg.sep != nil {
				end = seg.sep.index
			}
			s := seg.tokens
			j := 0
			hadEnv := false
			if s[0].value == "env" {
				j, hadEnv = 1, true
			}
			for j < len(s) && dgAssignRE.MatchString(s[j].value) {
				j++
			}
			if j >= len(s) {
				if hadEnv {
					return nil, false
				}
			} else {
				head := s[j]
				switch {
				case head.raw != head.value:
					return nil, false
				case g1DataSkipHeads[head.value]:
				case g1DataHeads[head.value]:
					data = append(data, dgRng{head.index + len(head.raw), end})
				default:
					last := s[len(s)-1]
					literal := !strings.Contains(original[s[0].index:last.index+len(last.raw)], "$")
					if nested || !readOnlyVcsSegment(s, j, pipedInto, literal) {
						return nil, false
					}
				}
			}
		}
		if seg.sep != nil && seg.sep.value == "|" {
			piped = true
		}
	}

	ranges = append(ranges, data...)
	for _, h := range heredocs {
		for _, r := range data {
			if h.start >= r[0] && h.start < r[1] {
				ranges = append(ranges, dgRng{h.bodyStart, h.end})
				break
			}
		}
	}
	return ranges, true
}

// sqlDestroys reports a statement that drops, truncates or deletes without
// a meaningful WHERE clause.
func sqlDestroys(sql string) bool {
	masked := sqlMaskRE.ReplaceAllStringFunc(sql, func(m string) string {
		switch m[0] {
		case '"', '`', '[':
			return "identifier"
		}
		return " "
	})
	for _, stmt := range strings.Split(masked, ";") {
		if sqlDropRE.MatchString(stmt) {
			return true
		}
		if sqlDeleteRE.MatchString(stmt) {
			if !sqlWhereRE.MatchString(stmt) || sqlTrivialRE.MatchString(strings.TrimSpace(stmt)) {
				return true
			}
		}
	}
	return false
}

// removalTargets lists the plain operands of an `rm` invocation, or nil when
// any operand is quoted or escaped or the root guard is disabled.
func removalTargets(args []dgToken) []string {
	for _, t := range args {
		if t.raw != t.value || t.value == "--no-preserve-root" {
			return nil
		}
	}
	var out []string
	afterDashes := false
	for _, t := range args {
		switch {
		case afterDashes:
			out = append(out, t.value)
		case t.value == "--":
			afterDashes = true
		case !strings.HasPrefix(t.value, "-"):
			out = append(out, t.value)
		}
	}
	return out
}

// backtickBodies returns the bodies of backtick substitutions outside single
// quotes, with their escapes removed.
func backtickBodies(command string) []dgBacktick {
	s := dgBlankHeredocs(command)
	var out []dgBacktick
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '\\':
			i++
		case '\'':
			if !inDouble {
				inSingle = true
			}
		case '"':
			inDouble = !inDouble
		case '`':
			j := i + 1
			for j < len(s) {
				if s[j] == '\\' {
					j += 2
					continue
				}
				if s[j] == '`' {
					break
				}
				j++
			}
			if j >= len(s) {
				return out
			}
			out = append(out, dgBacktick{body: backtickEsc.ReplaceAllString(s[i+1:j], "$1"), index: i})
			i = j
		}
	}
	return out
}

func g1HasValue(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func g1AnyMatch(re *regexp.Regexp, values []string) bool {
	for _, v := range values {
		if re.MatchString(v) {
			return true
		}
	}
	return false
}

// recognizeDestructiveCommands finds destructive commands in executable
// positions, following shells, eval, find -exec, $(...) and backticks up to
// depth 4.
func recognizeDestructiveCommands(command string, depth int) []destructiveMatch {
	if depth > 4 {
		return nil
	}
	var out []destructiveMatch
	leadingRemovals := depth == 0
	var prevTokens []dgToken
	prevSep := ""
	for _, seg := range g1SplitSegments(dgTokenize(command, true)) {
		tokens := seg.tokens
		sepRaw, sepValue := "", ""
		if seg.sep != nil {
			sepRaw, sepValue = seg.sep.raw, seg.sep.value
		}
		cursor := dgHeadCursor(tokens)
		var head dgToken
		var args []string
		if cursor < len(tokens) {
			head = tokens[cursor]
			for _, t := range tokens[cursor+1:] {
				args = append(args, t.value)
			}
		}
		name := dgExecutable(head.value)
		add := func(m destructiveMatch) {
			m.TriggerIndex = head.index
			out = append(out, m)
		}
		nested := func(c string) {
			for _, m := range recognizeDestructiveCommands(c, depth+1) {
				m.TriggerIndex = head.index
				out = append(out, m)
			}
		}
		recorded := false

		switch {
		case g1Shells[name]:
			for k, a := range args {
				if shellFlagRE.MatchString(a) {
					if k+1 < len(args) && args[k+1] != "" {
						nested(args[k+1])
					}
					break
				}
			}
		case name == "eval":
			rest := args
			if len(rest) > 0 && rest[0] == "--" {
				rest = rest[1:]
			}
			nested(strings.Join(rest, " "))
		case g1SQLClients[name]:
			var payloads []string
			for _, a := range args {
				payloads = append(payloads, cmdPrefixRE.ReplaceAllString(a, ""))
			}
			text := command[head.index:]
			firstLineEnd := strings.IndexByte(text, '\n')
			if firstLineEnd < 0 {
				firstLineEnd = len(text)
			}
			for _, h := range dgFindHeredocs(text) {
				if h.start < firstLineEnd {
					payloads = append(payloads, text[h.bodyStart:h.delimStart])
				}
				break
			}
			if prevSep == "|" && len(prevTokens) > 0 {
				if exe := dgExecutable(prevTokens[0].value); exe == "echo" || exe == "printf" {
					var parts []string
					for _, t := range prevTokens[1:] {
						parts = append(parts, t.value)
					}
					payloads = append(payloads, pctSRE.ReplaceAllString(strings.Join(parts, " "), ""))
				}
			}
			for _, p := range payloads {
				if sqlDestroys(p) {
					add(destructiveMatch{Kind: kindDatabase})
					break
				}
			}
		case name == "rm":
			if g1AnyMatch(recursiveRE, args) || g1HasValue(args, "--recursive") {
				m := destructiveMatch{Kind: kindFilesystem, HardDeny: g1AnyMatch(rootTargetRE, args)}
				if leadingRemovals && g1LeadingSeps[sepRaw] && cursor == 0 && head.raw == "rm" {
					if targets := removalTargets(tokens[1:]); targets != nil {
						m.RemovalTargets = targets
						recorded = true
					}
				}
				add(m)
			}
		case name == "find":
			if g1HasValue(args, "-delete") {
				add(destructiveMatch{Kind: kindFilesystem})
			}
			rest := tokens[cursor+1:]
			for k := 0; k < len(rest); k++ {
				if rest[k].value != "-exec" && rest[k].value != "-execdir" {
					continue
				}
				invocation := rest[k+1:]
				end := -1
				for q, t := range invocation {
					if t.value == ";" || t.value == "+" {
						end = q
						break
					}
				}
				if end < 0 {
					nested(g1JoinRaw(invocation))
					break
				}
				nested(g1JoinRaw(invocation[:end]))
				k += 1 + end
			}
		case name == "git":
			k := 0
			for k < len(args) && strings.HasPrefix(args[k], "-") {
				if g1GitValueOpts[args[k]] {
					k++
				}
				k++
			}
			action := ""
			var flags []string
			if k < len(args) {
				action = args[k]
				flags = args[k+1:]
			}
			force := g1AnyMatch(forceRE, flags)
			hard := (action == "reset" && g1HasValue(flags, "--hard")) ||
				(action == "clean" && force) || (action == "push" && force)
			branchDelete := action == "branch" && (g1AnyMatch(shortDeleteD, flags) ||
				(force && (g1HasValue(flags, "--delete") || g1AnyMatch(shortDeleted, flags))))
			if hard || branchDelete || g1GitPlainActs[action] ||
				(action == "checkout" && (force || g1HasValue(flags, "--"))) ||
				(action == "stash" && len(flags) > 0 && (flags[0] == "drop" || flags[0] == "clear")) {
				add(destructiveMatch{Kind: kindGit, HardDeny: hard})
			}
		}

		if !recorded && !(len(tokens) == 0 && sepRaw == "\n") {
			leadingRemovals = false
		}
		prevTokens = tokens
		prevSep = sepValue
	}

	for _, b := range backtickBodies(command) {
		for _, m := range recognizeDestructiveCommands(b.body, depth+1) {
			m.TriggerIndex = b.index
			out = append(out, m)
		}
	}
	return out
}

func g1JoinRaw(toks []dgToken) string {
	parts := make([]string, len(toks))
	for i, t := range toks {
		parts[i] = t.raw
	}
	return strings.Join(parts, " ")
}

// dgCatastrophic reports a command that must never run without the user:
// a hard recognizer match, or a denied pattern outside any data argument.
func dgCatastrophic(command string) bool {
	for _, m := range recognizeDestructiveCommands(command, 0) {
		if m.HardDeny {
			return true
		}
	}
	ranges := dataArgumentRanges(command)
	for _, p := range deniedBashPatterns {
		for _, loc := range p.core.FindAllStringIndex(command, -1) {
			rest := command[loc[1]:]
			ok := true
			for _, c := range p.conditions {
				if !c.MatchString(rest) {
					ok = false
					break
				}
			}
			if !ok || g1InRanges(loc[0], ranges) {
				continue
			}
			return true
		}
	}
	return false
}

func g1InRanges(pos int, ranges []dgRng) bool {
	for _, r := range ranges {
		if pos >= r[0] && pos < r[1] {
			return true
		}
	}
	return false
}

// checkDestructive denies catastrophic commands everywhere and every
// recognized destructive command in a subagent.
func checkDestructive(in Input) Decision {
	command := shellCommand(in)
	if command == "" {
		return Decision{}
	}
	catastrophic := dgCatastrophic(command)
	if !catastrophic && len(recognizeDestructiveCommands(command, 0)) == 0 {
		return Decision{}
	}
	if in.AgentID != "" {
		return Decision{Action: Deny, Reason: dgReasonPrefix + "a recognized destructive command; children cannot authorize data loss." + dgReasonSuffix}
	}
	if catastrophic {
		return Decision{Action: Deny, Reason: dgReasonPrefix + "a catastrophic command (root or home removal, hard reset, force push or recursive permission change)." + dgReasonSuffix}
	}
	return Decision{}
}
