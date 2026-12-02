package guard

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Port of gentle-shell lib/delivered-test-lint.ts: a delivered test must pass in
// any clone, so it may not read git history at a fixed commit or point TMPDIR
// inside the working directory. gentle-shell's path rule already covers
// `_test.go`; no Go naming was added.

var (
	testPathPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(^|[\\/])(tests?|__tests__|spec)[\\/]`),
		regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$`),
		regexp.MustCompile(`_test\.go$`),
		regexp.MustCompile(`(^|[\\/])test_[^\\/]*\.py$`),
	}
	historyCommand = regexp.MustCompile(`\bgit\b[^\n]{0,40}?\b(show|checkout|diff|cat-file|archive)\b([^\n]{0,80})`)
	commitID       = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)
	// `=` but not `==`/`===`: the operator is captured so the caller can skip comparisons.
	tmpdirAssignment = regexp.MustCompile(`\bTMPDIR["']?\]?\s*(:|=)(\s*)([^\n;,}]*)`)
	workingDirectory = regexp.MustCompile(`\$PWD|\$\{PWD\}|\$\(pwd\)|process\.cwd\(\)|__dirname|import\.meta\.dirname|os\.getcwd\(\)`)
	relativePath     = regexp.MustCompile("^\\s*[\"'`]?(?:\\.{1,2}[/\\\\\\w-]|[\\w.-]+[/\\\\])")
)

func isTestFilePath(path string) bool {
	for _, p := range testPathPatterns {
		if p.MatchString(path) {
			return true
		}
	}
	return false
}

// deliveredTestViolation returns why this test content cannot be delivered, or "".
func deliveredTestViolation(content string) string {
	for _, m := range historyCommand.FindAllStringSubmatch(content, -1) {
		for _, id := range commitID.FindAllString(m[2], -1) {
			if strings.ContainsAny(id, "0123456789") && strings.ContainsAny(id, "abcdef") {
				return "reads git history at a fixed commit (`git " + m[1] + " " + id + "`), which fails in another clone"
			}
		}
	}
	for _, m := range tmpdirAssignment.FindAllStringSubmatchIndex(content, -1) {
		op, gap, value := content[m[2]:m[3]], content[m[4]:m[5]], content[m[6]:m[7]]
		if op == "=" && gap == "" && strings.HasPrefix(value, "=") {
			continue
		}
		if workingDirectory.MatchString(value) || relativePath.MatchString(value) {
			return "points TMPDIR inside the working directory (`" + strings.TrimSpace(content[m[0]:m[1]][len("TMPDIR"):]) + "`), so test scratch enters the diff"
		}
	}
	return ""
}

func writtenText(in Input) (string, bool) {
	str := func(m map[string]any, k string) (string, bool) { s, ok := m[k].(string); return s, ok }
	if in.ToolName == "Write" {
		return str(in.ToolInput, "content")
	}
	var parts []string
	if s, ok := str(in.ToolInput, "new_string"); ok {
		parts = append(parts, s)
	}
	if edits, ok := in.ToolInput["edits"].([]any); ok {
		for _, e := range edits {
			if m, ok := e.(map[string]any); ok {
				if s, ok := str(m, "new_string"); ok {
					parts = append(parts, s)
				}
			}
		}
	}
	return strings.Join(parts, "\n"), len(parts) > 0
}

// judgedPath: an absolute path inside the session cwd is judged by its relative part.
func judgedPath(path, cwd string) string {
	if cwd == "" || !filepath.IsAbs(path) {
		return path
	}
	rel, err := filepath.Rel(cwd, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return rel
}

// checkDeliveredTest denies writing a test file that cannot pass in another clone.
func checkDeliveredTest(in Input) Decision {
	switch in.ToolName {
	case "Write", "Edit", "MultiEdit":
	default:
		return Decision{}
	}
	path, _ := in.ToolInput["file_path"].(string)
	if path == "" || !isTestFilePath(judgedPath(path, in.Cwd)) {
		return Decision{}
	}
	text, ok := writtenText(in)
	if !ok {
		return Decision{}
	}
	violation := deliveredTestViolation(text)
	if violation == "" {
		return Decision{}
	}
	return Decision{Action: Deny, Reason: "lsh safety policy blocked this test write: " + path + " " + violation +
		". Delivered tests must pass in any clone: build the previous behavior from a fixture instead of git history, and create scratch with mktemp outside the repository. Run differential checks against a scratch copy of the base and do not commit them as tests. Ask the user for an explicit safer plan."}
}
