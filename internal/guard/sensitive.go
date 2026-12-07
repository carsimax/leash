package guard

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var (
	sshDirectoryPattern = regexp.MustCompile(`(^|/)\.ssh(?:/|$)`)
	envPathPattern      = regexp.MustCompile(`(^|/)\.env(?:$|[./_-])`)

	// sensitivePatterns are matched against a normalized (lower-case,
	// forward-slash) path.
	sensitivePatterns = []*regexp.Regexp{
		sshDirectoryPattern,
		regexp.MustCompile(`(^|/)\.credentials(?:/|$)`),
		regexp.MustCompile(`(^|/)library/keychains(?:/|$)`),
		regexp.MustCompile(`(^|/)\.aws/credentials$`),
		regexp.MustCompile(`(^|/)\.config/gh/hosts\.ya?ml$`),
		regexp.MustCompile(`(^|/)secrets(?:/|$)`),
		envPathPattern,
		regexp.MustCompile(`(^|/)\.(?:envrc|netrc)(?:$|/)`),
		regexp.MustCompile(`(^|/)auth\.json$`),
		regexp.MustCompile(`\.(?:pem|key|p12|pfx)$`),
	}

	envFileName = regexp.MustCompile(`(^|/)\.env(?:[._-][^/]*)?$`)

	g1Continuation   = regexp.MustCompile(`\\\r?\n`)
	g1VarRef         = regexp.MustCompile(`\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})`)
	g1LeadingVarRef  = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})`)
	g1NameSeparators = regexp.MustCompile("[\\s$()`]+")
	g1ScriptSyntax   = regexp.MustCompile("[\\s;|&<>(){}$`'\"\\\\]")

	// exposingCommands are command names that can reveal, copy, send, edit
	// or remove a file's content when one of their words is a sensitive path.
	exposingCommands = setOf(
		"cat", "tac", "nl", "head", "tail", "less", "more", "bat", "strings", "xxd", "hexdump", "od", "base64",
		"grep", "egrep", "fgrep", "rg", "ag", "sed", "awk", "cut", "sort", "uniq", "paste", "column", "diff", "cmp",
		"jq", "yq", "wc", "sha256sum", "shasum", "sha1sum", "md5sum", "md5", "zcat", "zless", "gsed", "gawk", "ggrep",
		"openssl", "find", "fd", "xargs", "parallel", "gpg", "sops", "age", "ansible-vault", "printenv", "env",
		"cd", "pushd",
		"cp", "mv", "ln", "dd", "tee", "tar", "zip", "unzip", "gzip", "bzip2", "xz", "zstd", "7z", "ditto",
		"rsync", "pbcopy", "xclip", "wl-copy",
		"scp", "sftp", "curl", "wget", "http", "xh", "nc", "ncat", "socat", "ftp", "rclone", "aws", "gsutil", "gh", "git",
		"kubectl",
		"vi", "vim", "nvim", "view", "vimdiff", "nano", "emacs", "code", "cursor", "subl", "zed", "hx", "micro", "open",
		"xdg-open",
		"rm", "shred", "truncate", "unlink",
	)

	g1SSHWriters = setOf("install", "touch", "ssh-keygen", "ssh-copy-id", "mkdir")
)

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}

func matchesSensitivePathPattern(normalized string) bool {
	for _, p := range sensitivePatterns {
		if p.MatchString(normalized) {
			return true
		}
	}
	return false
}

// isEnvFilePath reports a dotenv file that no stricter pattern also covers.
func isEnvFilePath(normalized string) bool {
	if !envFileName.MatchString(normalized) {
		return false
	}
	for _, p := range sensitivePatterns {
		if p == envPathPattern {
			continue
		}
		if p.MatchString(normalized) {
			return false
		}
	}
	return true
}

func normalizePolicyPath(value string) string {
	v := strings.TrimSpace(value)
	if v == "~" || strings.HasPrefix(v, "~/") || strings.HasPrefix(v, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			v = home + v[1:]
		}
	}
	v = strings.ReplaceAll(v, `\`, "/")
	return strings.ToLower(v)
}

func sensitivePathBlock(path string) Decision {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, path)
	return Decision{Action: Ask, Reason: "lsh safety policy requires confirmation to access sensitive path: " + clean}
}

func checkSensitivePaths(in Input) Decision {
	var key string
	switch in.ToolName {
	case "Read", "Edit", "Write", "MultiEdit":
		key = "file_path"
	case "NotebookEdit":
		key = "notebook_path"
	case "Grep", "Glob", "LS":
		key = "path"
	case "Bash":
		cmd, _ := in.ToolInput["command"].(string)
		if path, ok := findSensitiveCommandPath(cmd); ok {
			return sensitivePathBlock(path)
		}
		return Decision{}
	default:
		return Decision{}
	}
	path, _ := in.ToolInput[key].(string)
	if path == "" {
		return Decision{}
	}
	if matchesSensitivePathPattern(normalizePolicyPath(path)) {
		return sensitivePathBlock(path)
	}
	if in.Cwd != "" && !filepath.IsAbs(path) && !strings.HasPrefix(path, "~") {
		if matchesSensitivePathPattern(normalizePolicyPath(filepath.Join(in.Cwd, path))) {
			return sensitivePathBlock(path)
		}
	}
	return Decision{}
}

// commandName is the base name of a word, lower-cased.
func commandName(word string) string {
	if i := strings.LastIndex(word, "/"); i >= 0 {
		word = word[i+1:]
	}
	return strings.ToLower(word)
}

// dropQuoteDollar removes the `$` of `$'...'` and `$"..."` unless escaped.
func dropQuoteDollar(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) && (s[i+1] == '\'' || s[i+1] == '"') && (i == 0 || s[i-1] != '\\') {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// commandLineNames lists every word piece of the command as a possible
// command name, not only the segment heads.
func commandLineNames(command string) []string {
	cleaned := dropQuoteDollar(g1Continuation.ReplaceAllString(command, ""))
	var names []string
	for _, word := range shellCommandWords(cleaned) {
		word = g1VarRef.ReplaceAllString(word, " ")
		for _, piece := range g1NameSeparators.Split(word, -1) {
			if piece != "" {
				names = append(names, commandName(piece))
			}
		}
	}
	return names
}

func shellCommandWords(command string) []string {
	var words []string
	for _, seg := range shellCommandSegments(command) {
		words = append(words, seg...)
	}
	return words
}

// shellCommandSegments splits a command into segments of words with a small
// shell-like lexer: quotes group, a backslash escapes one rune, and any of
// `;|&()<>` or a line break ends the segment.
func shellCommandSegments(command string) [][]string {
	var (
		segments [][]string
		words    []string
		cur      []rune
		started  bool
	)
	endWord := func() {
		if started {
			words = append(words, string(cur))
		}
		cur = cur[:0]
		started = false
	}
	endSegment := func() {
		endWord()
		if len(words) > 0 {
			segments = append(segments, words)
		}
		words = nil
	}
	rs := []rune(command)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\'':
			started = true
			j := i + 1
			for j < len(rs) && rs[j] != '\'' {
				cur = append(cur, rs[j])
				j++
			}
			i = j
		case r == '"':
			started = true
			j := i + 1
			for j < len(rs) && !(rs[j] == '"' && rs[j-1] != '\\') {
				cur = append(cur, rs[j])
				j++
			}
			i = j
		case r == '\\' && i+1 < len(rs):
			cur = append(cur, rs[i+1])
			started = true
			i++
		case strings.ContainsRune(";|&()<>\n\r", r):
			endSegment()
		case unicode.IsSpace(r):
			endWord()
		default:
			cur = append(cur, r)
			started = true
		}
	}
	endSegment()
	return segments
}

// findSensitiveCommandPath returns the first word of a Bash command that names
// a sensitive path in a position where it could be read, run or written.
func findSensitiveCommandPath(command string) (string, bool) {
	segments := shellCommandSegments(command)
	names := commandLineNames(command)
	exposed, sourced, sshWriter := false, false, false
	for _, n := range names {
		if exposingCommands[n] {
			exposed = true
		}
		if n == "." || n == "source" {
			sourced = true
		}
		if g1SSHWriters[n] {
			sshWriter = true
		}
	}
	for _, words := range segments {
		isSSHSegment := commandName(words[0]) == "ssh"
		for i, word := range words {
			path := strings.ReplaceAll(word, "`", "")
			normalized := normalizePolicyPath(path)
			if !matchesSensitivePathPattern(normalized) {
				continue
			}
			isScript := g1ScriptSyntax.MatchString(g1LeadingVarRef.ReplaceAllString(word, ""))
			identity := isSSHSegment && i > 0 && words[i-1] == "-i"
			if i == 0 || exposed || isScript ||
				(sourced && !isEnvFilePath(normalized)) ||
				(sshWriter && sshDirectoryPattern.MatchString(normalized) && !identity) {
				return path, true
			}
		}
	}
	return "", false
}
