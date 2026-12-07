package oddsignal

import (
	"regexp"
	"strings"
)

var (
	g1HarmlessRedirects = regexp.MustCompile(`\s*(\d?>&\d|&?\d?>\s*/dev/null)`)
	g1LeadingKeyword    = regexp.MustCompile(`^(do|then|else|elif|if|while|until|time|!|\{|\()\s+`)
	g1LeadingEnv        = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|[^\s"'])*\s+)+\S`)
	g1GitGlobalOpts     = regexp.MustCompile(`^git\s+((-C|-c)\s+\S+\s+|--no-pager\s+)+`)

	// g1Neutral segments neither explore nor change anything.
	g1Neutral = []*regexp.Regexp{
		regexp.MustCompile(`^(cd|pushd|popd|echo|printf|sleep|true|false|export|set)\b`),
		regexp.MustCompile(`^(done|fi|esac|\}|\))$`),
		regexp.MustCompile(`^for\s+\w+(\s+in\b.*)?$`),
		regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|[^\s"'])*(\s+|$))+$`),
	}

	g1GitListFlag = `(\s+(-a|-r|-l|-v|-vv|-n\d*|--all|--remotes|--list|--show-current|--contains|--merged|--no-merged|--points-at|--sort=\S+)(\s+[^-\s]\S*)?)*$`

	// g1Exploring segments only read.
	g1Exploring = []*regexp.Regexp{
		regexp.MustCompile(`^git\s+(status|log|diff|show|blame|rev-parse|rev-list|merge-base|ls-files|ls-remote|ls-tree|cat-file|describe|shortlog|reflog|grep|check-ignore|for-each-ref|name-rev|count-objects)\b`),
		regexp.MustCompile(`^git\s+(branch|tag)` + g1GitListFlag),
		regexp.MustCompile(`^git\s+remote(\s+(-v|--verbose|show|get-url)\b.*)?$`),
		regexp.MustCompile(`^git\s+(worktree|stash)\s+list\b`),
		regexp.MustCompile(`^git\s+config\s+(--get|--get-all|--get-regexp|-l|--list)\b`),
		regexp.MustCompile(`^gh\s+(pr|issue|repo|release)\s+(view|list|diff|status)\b`),
		regexp.MustCompile(`^(ls|cat|head|tail|grep|egrep|rg|wc|pwd|tree|stat|file|which|type|readlink|realpath|dirname|basename|cut|uniq|tr|nl|column|strings|diff|cmp|od|xxd|hexdump|shasum|sha256sum|md5|md5sum|du|df|date|uname|whoami|ps|pgrep|lsof|jq|awk)\b`),
		regexp.MustCompile(`^command\s+-v\b`),
		regexp.MustCompile(`^(\[\[?|test)\s`),
	}

	// g1Guarded commands are read-only unless their forbidden flag appears.
	g1Guarded = []struct{ command, forbidden *regexp.Regexp }{
		{regexp.MustCompile(`^sort\b`), regexp.MustCompile(`\s(-o|--output)\b`)},
		{regexp.MustCompile(`^sed\b`), regexp.MustCompile(`\s(-[a-zA-Z]*i|--in-place)\b`)},
		{regexp.MustCompile(`^find\b`), regexp.MustCompile(`\s-(delete|exec|execdir|ok|okdir|fprint\w*)\b`)},
	}
)

func matchesAny(patterns []*regexp.Regexp, s string) bool {
	for _, p := range patterns {
		if p.MatchString(s) {
			return true
		}
	}
	return false
}

// splitSegments splits a command on `;`, `|`, `||`, `&`, `&&` and newlines
// outside quotes. `&` next to `>` belongs to a redirection.
func splitSegments(c string) []string {
	var segments []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		segments = append(segments, cur.String())
		cur.Reset()
	}
	for i := 0; i < len(c); i++ {
		ch := c[i]
		if quote != 0 {
			cur.WriteByte(ch)
			if quote == '"' && ch == '\\' && i+1 < len(c) {
				i++
				cur.WriteByte(c[i])
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\\':
			cur.WriteByte(ch)
			if i+1 < len(c) {
				i++
				cur.WriteByte(c[i])
			}
		case '\'', '"':
			quote = ch
			cur.WriteByte(ch)
		case ';', '\n':
			flush()
		case '|':
			if i+1 < len(c) && c[i+1] == '|' {
				i++
			}
			flush()
		case '&':
			if (i > 0 && c[i-1] == '>') || (i+1 < len(c) && c[i+1] == '>') {
				cur.WriteByte(ch)
				continue
			}
			if i+1 < len(c) && c[i+1] == '&' {
				i++
			}
			flush()
		default:
			cur.WriteByte(ch)
		}
	}
	flush()
	return segments
}

// strip normalizes a segment: harmless redirections, leading keywords and
// assignments, and git global options are removed.
func strip(seg string) string {
	s := strings.TrimSpace(g1HarmlessRedirects.ReplaceAllString(seg, ""))
	for {
		loc := g1LeadingKeyword.FindStringIndex(s)
		if loc == nil {
			break
		}
		s = s[loc[1]:]
	}
	if loc := g1LeadingEnv.FindStringIndex(s); loc != nil {
		s = s[loc[1]-1:]
	}
	return g1GitGlobalOpts.ReplaceAllString(s, "git ")
}

func writesFile(seg string) bool {
	return strings.Contains(g1HarmlessRedirects.ReplaceAllString(seg, ""), ">")
}

func readOnly(seg string) bool {
	if matchesAny(g1Exploring, seg) {
		return true
	}
	for _, g := range g1Guarded {
		if g.command.MatchString(seg) {
			return !g.forbidden.MatchString(seg)
		}
	}
	return false
}

// ExploringCommand reports a shell command made only of read-only inspection
// (plus neutral segments), with at least one read-only segment.
func ExploringCommand(command string) bool {
	if strings.Contains(command, "$(") || strings.Contains(command, "`") {
		return false
	}
	seen := false
	for _, seg := range splitSegments(command) {
		s := strip(seg)
		if s == "" {
			continue
		}
		writes := writesFile(s)
		if !writes && matchesAny(g1Neutral, s) {
			continue
		}
		if writes || !readOnly(s) {
			return false
		}
		seen = true
	}
	return seen
}
