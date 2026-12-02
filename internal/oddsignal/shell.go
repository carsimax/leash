package oddsignal

import (
	"regexp"
	"strings"
)

// Minimal port of gentle-shell's inferOddPhase "exploring" for shell commands.
// shortcut: a command containing `$(` or a backtick is never exploring (gentle
// classifies each substitution), upgrade if that undercounts in practice.

var (
	harmlessRedirects = regexp.MustCompile(`\s*(\d?>&\d|&?\d?>\s*/dev/null)`)
	leadingKeyword    = regexp.MustCompile(`^(do|then|else|elif|if|while|until|time|!|\{|\()\s+`)
	leadingEnv        = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|[^\s"'])*\s+)+\S`)
	gitGlobalOpts     = regexp.MustCompile(`^git\s+((-C|-c)\s+\S+\s+|--no-pager\s+)+`)
	neutral           = []*regexp.Regexp{
		regexp.MustCompile(`^(cd|pushd|popd|echo|printf|sleep|true|false|export|set)\b`),
		regexp.MustCompile(`^(done|fi|esac|\}|\))$`),
		regexp.MustCompile(`^for\s+\w+(\s+in\b.*)?$`),
		regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|[^\s"'])*(\s+|$))+$`),
	}
	gitListFlag = `(\s+(-a|-r|-l|-v|-vv|-n\d*|--all|--remotes|--list|--show-current|--contains|--merged|--no-merged|--points-at|--sort=\S+)(\s+[^-\s]\S*)?)*$`
	exploring   = []*regexp.Regexp{
		regexp.MustCompile(`^git\s+(status|log|diff|show|blame|rev-parse|rev-list|merge-base|ls-files|ls-remote|ls-tree|cat-file|describe|shortlog|reflog|grep|check-ignore|for-each-ref|name-rev|count-objects)\b`),
		regexp.MustCompile(`^git\s+(branch|tag)` + gitListFlag),
		regexp.MustCompile(`^git\s+remote(\s+(-v|--verbose|show|get-url)\b.*)?$`),
		regexp.MustCompile(`^git\s+(worktree|stash)\s+list\b`),
		regexp.MustCompile(`^git\s+config\s+(--get|--get-all|--get-regexp|-l|--list)\b`),
		regexp.MustCompile(`^gh\s+(pr|issue|repo|release)\s+(view|list|diff|status)\b`),
		regexp.MustCompile(`^(ls|cat|head|tail|grep|egrep|rg|wc|pwd|tree|stat|file|which|type|readlink|realpath|dirname|basename|cut|uniq|tr|nl|column|strings|diff|cmp|od|xxd|hexdump|shasum|sha256sum|md5|md5sum|du|df|date|uname|whoami|ps|pgrep|lsof|jq|awk)\b`),
		regexp.MustCompile(`^command\s+-v\b`),
		regexp.MustCompile(`^(\[\[?|test)\s`),
	}
	// RE2 has no lookahead: each (command, forbidden flags) pair is checked by hand.
	guarded = []struct{ cmd, bad *regexp.Regexp }{
		{regexp.MustCompile(`^sort\b`), regexp.MustCompile(`\s(-o|--output)\b`)},
		{regexp.MustCompile(`^sed\b`), regexp.MustCompile(`\s(-[a-zA-Z]*i|--in-place)\b`)},
		{regexp.MustCompile(`^find\b`), regexp.MustCompile(`\s-(delete|exec|execdir|ok|okdir|fprint\w*)\b`)},
	}
)

// ExploringCommand reports whether every segment of a shell command is
// read-only inspection (neutral segments such as cd are ignored).
func ExploringCommand(command string) bool {
	if strings.Contains(command, "$(") || strings.Contains(command, "`") {
		return false
	}
	found := false
	for _, seg := range splitSegments(command) {
		seg = strip(seg)
		if seg == "" || (!writesFile(seg) && matchesAny(neutral, seg)) {
			continue
		}
		if writesFile(seg) || !readOnly(seg) {
			return false
		}
		found = true
	}
	return found
}

func readOnly(seg string) bool {
	if matchesAny(exploring, seg) {
		return true
	}
	for _, g := range guarded {
		if g.cmd.MatchString(seg) {
			return !g.bad.MatchString(seg)
		}
	}
	return false
}

func matchesAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func writesFile(seg string) bool {
	return strings.Contains(harmlessRedirects.ReplaceAllString(seg, ""), ">")
}

func strip(seg string) string {
	seg = strings.TrimSpace(harmlessRedirects.ReplaceAllString(seg, ""))
	for leadingKeyword.MatchString(seg) {
		seg = leadingKeyword.ReplaceAllString(seg, "")
	}
	if loc := leadingEnv.FindStringIndex(seg); loc != nil {
		seg = seg[loc[1]-1:]
	}
	return gitGlobalOpts.ReplaceAllString(seg, "git ")
}

// splitSegments splits on top-level && || ; | & and newlines, never inside quotes
// and never on the & of a redirection (2>&1, &>/dev/null).
func splitSegments(c string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(c); i++ {
		ch := c[i]
		switch {
		case quote != 0:
			cur.WriteByte(ch)
			if ch == '\\' && quote == '"' && i+1 < len(c) {
				i++
				cur.WriteByte(c[i])
			} else if ch == quote {
				quote = 0
			}
		case ch == '\\' && i+1 < len(c):
			cur.WriteByte(ch)
			i++
			cur.WriteByte(c[i])
		case ch == '\'' || ch == '"':
			quote = ch
			cur.WriteByte(ch)
		case ch == ';' || ch == '|' || ch == '\n' || (ch == '&' && !(i > 0 && c[i-1] == '>') && !(i+1 < len(c) && c[i+1] == '>')):
			out = append(out, cur.String())
			cur.Reset()
			if (ch == '|' || ch == '&') && i+1 < len(c) && c[i+1] == ch {
				i++
			}
		default:
			cur.WriteByte(ch)
		}
	}
	return append(out, cur.String())
}
