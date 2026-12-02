package guard

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Port of gentle-shell lib/sensitive-paths.ts and the sensitive-path tool rule
// in extensions/gentle-ai.ts. The desktop-folder guard is gentle-shell specific
// and is not ported.

var (
	envPathPattern      = regexp.MustCompile(`(^|/)\.env(?:$|[./_-])`)
	envFileName         = regexp.MustCompile(`(^|/)\.env(?:[._-][^/]*)?$`)
	sshDirectoryPattern = regexp.MustCompile(`(^|/)\.ssh(?:/|$)`)
	sensitivePatterns   = []*regexp.Regexp{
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
)

// matchesSensitivePathPattern matches a path already lowercased with forward slashes.
func matchesSensitivePathPattern(normalized string) bool {
	for _, p := range sensitivePatterns {
		if p.MatchString(normalized) {
			return true
		}
	}
	return false
}

// isEnvFilePath: the last component is an env file name and no other pattern denies it.
func isEnvFilePath(normalized string) bool {
	if !envFileName.MatchString(normalized) {
		return false
	}
	for _, p := range sensitivePatterns {
		if p != envPathPattern && p.MatchString(normalized) {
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
	return strings.ToLower(strings.ReplaceAll(v, `\`, "/"))
}

func sensitivePathBlock(path string) Decision {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, path)
	return Decision{Action: Deny, Reason: "lsh safety policy blocked access to sensitive path: " + clean + ". Ask the user for an explicit safer plan."}
}

// checkSensitivePaths denies file tools and Bash commands that touch a sensitive path.
func checkSensitivePaths(in Input) Decision {
	key := ""
	switch in.ToolName {
	case "Read", "Edit", "Write", "MultiEdit":
		key = "file_path"
	case "NotebookEdit":
		key = "notebook_path"
	case "Grep", "Glob", "LS": // gentle-shell guards the path of grep, find and ls too
		key = "path"
	case "Bash":
		cmd, _ := in.ToolInput["command"].(string)
		if p, ok := findSensitiveCommandPath(cmd); ok {
			return sensitivePathBlock(p)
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
	// A relative path may sit under a sensitive working directory.
	if in.Cwd != "" && !filepath.IsAbs(path) && !strings.HasPrefix(path, "~") {
		if matchesSensitivePathPattern(normalizePolicyPath(filepath.Join(in.Cwd, path))) {
			return sensitivePathBlock(path)
		}
	}
	return Decision{}
}

var exposingCommands = setOf(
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

var sshWriterCommands = setOf("install", "touch", "ssh-keygen", "ssh-copy-id", "mkdir")

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, i := range items {
		m[i] = true
	}
	return m
}

var (
	// A word with whitespace or shell syntax left after quote removal is a script, not a path.
	shellScriptSyntax        = regexp.MustCompile("[\\s;|&<>(){}$`'\"\\\\]")
	leadingVariableReference = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})`)
	variableReference        = regexp.MustCompile(`\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})`)
	lineContinuation         = regexp.MustCompile(`\\\r?\n`)
	nameSplit                = regexp.MustCompile("[\\s$()`]+")
)

func commandName(word string) string {
	return strings.ToLower(word[strings.LastIndex(word, "/")+1:])
}

// dropQuoteDollar removes the `$` of bash's $'...' and $"..." quoting, keeping an escaped `\$`.
func dropQuoteDollar(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) && (s[i+1] == '\'' || s[i+1] == '"') && (i == 0 || s[i-1] != '\\') {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func commandLineNames(command string) []string {
	var names []string
	words := shellCommandWords(dropQuoteDollar(lineContinuation.ReplaceAllString(command, "")))
	for _, w := range words {
		for _, piece := range nameSplit.Split(variableReference.ReplaceAllString(w, " "), -1) {
			if piece != "" {
				names = append(names, commandName(piece))
			}
		}
	}
	return names
}

func shellCommandWords(command string) []string {
	var out []string
	for _, seg := range shellCommandSegments(command) {
		out = append(out, seg...)
	}
	return out
}

func isShellSeparator(r rune) bool {
	return strings.ContainsRune(";|&()<>\n\r", r)
}

func shellCommandSegments(command string) [][]string {
	var segments [][]string
	var words []string
	var word []rune
	started := false
	flush := func() {
		if started {
			words = append(words, string(word))
		}
		word, started = nil, false
	}
	endSegment := func() {
		flush()
		if len(words) > 0 {
			segments = append(segments, words)
		}
		words = nil
	}
	c := []rune(command)
	indexFrom := func(ch rune, from int) int {
		for i := from; i < len(c); i++ {
			if c[i] == ch {
				return i
			}
		}
		return -1
	}
	for i := 0; i < len(c); i++ {
		ch := c[i]
		switch {
		case ch == '\'':
			started = true
			closing := indexFrom('\'', i+1)
			if closing < 0 {
				closing = len(c)
			}
			word = append(word, c[i+1:closing]...)
			i = closing
		case ch == '"':
			started = true
			closing := indexFrom('"', i+1)
			for closing > 0 && c[closing-1] == '\\' {
				closing = indexFrom('"', closing+1)
			}
			if closing < 0 {
				closing = len(c)
			}
			word = append(word, c[i+1:closing]...)
			i = closing
		case ch == '\\' && i+1 < len(c):
			i++
			word = append(word, c[i])
			started = true
		case isShellSeparator(ch):
			endSegment()
		case unicode.IsSpace(ch):
			flush()
		default:
			word = append(word, ch)
			started = true
		}
	}
	endSegment()
	return segments
}

func findSensitiveCommandPath(command string) (string, bool) {
	segments := shellCommandSegments(command)
	var exposed, sourced, namesSSHWriter bool
	for _, n := range commandLineNames(command) {
		exposed = exposed || exposingCommands[n]
		sourced = sourced || n == "." || n == "source"
		namesSSHWriter = namesSSHWriter || sshWriterCommands[n]
	}
	for _, words := range segments {
		isSSHSegment := commandName(words[0]) == "ssh"
		for i, word := range words {
			path := strings.ReplaceAll(word, "`", "")
			normalized := normalizePolicyPath(path)
			if !matchesSensitivePathPattern(normalized) {
				continue
			}
			isScript := shellScriptSyntax.MatchString(leadingVariableReference.ReplaceAllString(word, ""))
			sourcesNonEnv := sourced && !isEnvFilePath(normalized)
			isSSHIdentity := isSSHSegment && i > 0 && words[i-1] == "-i"
			isSSHWrite := namesSSHWriter && sshDirectoryPattern.MatchString(normalized) && !isSSHIdentity
			if i == 0 || exposed || isScript || sourcesNonEnv || isSSHWrite {
				return path, true
			}
		}
	}
	return "", false
}
