package cli

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Every `lsh review <verb>` continuation the product names in its own string
// literals must name a verb that is dispatched, and every --flag attributed to
// it must exist on that verb's real FlagSet. This proves the named command
// parses; whether it resolves the block is proven by execution elsewhere.

var (
	// The letter right after "review " keeps placeholders such as
	// `lsh review <capabilities|...>` out.
	namedContinuationInvocation = regexp.MustCompile(`lsh review ([a-z][a-z-]*)`)
	namedContinuationOpener     = regexp.MustCompile(`^review ([a-z][a-z-]*)[ :]`)
	namedContinuationFlag       = regexp.MustCompile(`--([a-z][a-z0-9-]*)`)
	namedContinuationPreVerb    = regexp.MustCompile(`args\[1\] == "([a-z][a-z-]*)"`)
	namedContinuationUsageFlag  = regexp.MustCompile(`(?m)^\s+--([a-z][a-z0-9-]*)(?: <value>)?$`)
)

var namedContinuationRerunTriggers = []string{"rerun with", "re-run with"}

const namedContinuationModeVerb = "mode"

type namedContinuationSite struct {
	file    string
	line    int
	verb    string
	flags   []string
	literal string
}

func namedContinuationFlagNames(text string) []string {
	var names []string
	for _, match := range namedContinuationFlag.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	return names
}

// namedContinuationArgv cuts a segment down to its command line: the line ends
// at a newline unless it ends in a backslash continuation, so flags on later
// prose lines are not attributed to the command above them.
func namedContinuationArgv(segment string) string {
	offset := 0
	for {
		next := strings.IndexByte(segment[offset:], '\n')
		if next < 0 {
			return segment
		}
		end := offset + next
		candidate := segment[:end]
		if !strings.HasSuffix(strings.TrimRight(candidate, " \t"), `\`) {
			return candidate
		}
		offset = end + 1
	}
}

func namedContinuationsInLiteral(value string) ([]namedContinuationSite, int) {
	var sites []namedContinuationSite
	unattributed := 0
	matches := namedContinuationInvocation.FindAllStringSubmatchIndex(value, -1)
	prefixEnd := len(value)
	if len(matches) > 0 {
		prefixEnd = matches[0][0]
	}

	if prefixFlags := namedContinuationFlagNames(value[:prefixEnd]); len(prefixFlags) > 0 {
		lowered := strings.ToLower(value)
		rerun := false
		for _, trigger := range namedContinuationRerunTriggers {
			if strings.Contains(lowered, trigger) {
				rerun = true
				break
			}
		}
		if rerun {
			if opener := namedContinuationOpener.FindStringSubmatch(value); opener != nil {
				sites = append(sites, namedContinuationSite{verb: opener[1], flags: prefixFlags, literal: value})
			} else {
				unattributed++
			}
		}
	}

	for i, match := range matches {
		end := len(value)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		argv := namedContinuationArgv(value[match[1]:end])
		sites = append(sites, namedContinuationSite{
			verb:    value[match[2]:match[3]],
			flags:   namedContinuationFlagNames(argv),
			literal: value,
		})
	}
	return sites, unattributed
}

func collectNamedContinuationSites(t *testing.T) []namedContinuationSite {
	t.Helper()
	var sites []namedContinuationSite
	unattributed := 0
	for _, dir := range []string{".", "../reviewtransaction"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			names = append(names, name)
		}
		sort.Strings(names)
		fset := token.NewFileSet()
		for _, name := range names {
			path := filepath.Join(dir, name)
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					return true
				}
				found, missed := namedContinuationsInLiteral(value)
				unattributed += missed
				line := fset.Position(literal.Pos()).Line
				for _, site := range found {
					site.file = path
					site.line = line
					sites = append(sites, site)
				}
				return true
			})
		}
	}
	if unattributed > 0 {
		t.Logf("%d rerun-style literal(s) named a flag with no resolvable verb in the same literal; out of scope for this guard", unattributed)
	}
	return sites
}

// reviewDispatchableReviewVerbs returns every review verb a user can reach:
// the verbs review_facade.go dispatches plus the ones internal/app routes
// before reaching the facade.
func reviewDispatchableReviewVerbs(t *testing.T) map[string]bool {
	t.Helper()
	verbs := reviewCommandDispatchVerbs(t)
	if len(verbs) == 0 {
		t.Fatal("found no dispatched review command verbs in review_facade.go; the extraction is stale")
	}
	source, err := os.ReadFile("../app/app.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	const armOpen = "\t\tcase \"review\":\n"
	start := strings.Index(text, armOpen)
	if start < 0 {
		t.Fatal("internal/app/app.go has no `case \"review\":` arm; the extraction is stale")
	}
	block := text[start+len(armOpen):]
	if next := strings.Index(block, "\t\tcase \""); next >= 0 {
		block = block[:next]
	}
	matches := namedContinuationPreVerb.FindAllStringSubmatch(block, -1)
	if len(matches) == 0 {
		t.Fatal("found no review sub-verb pre-dispatch in internal/app/app.go's `case \"review\":` block; the extraction is stale")
	}
	for _, match := range matches {
		verbs[match[1]] = true
	}
	return verbs
}

func namedContinuationVerbFlags(t *testing.T, verb string) map[string]bool {
	t.Helper()
	var buf bytes.Buffer
	var err error
	if verb == namedContinuationModeVerb {
		// mode builds its FlagSet after the operation word; every operation
		// shares the same set.
		err = RunReviewMode([]string{"status", "--help"}, &buf)
	} else {
		err = RunReview([]string{verb, "--help"}, &buf)
	}
	usage := buf.String()
	if err != nil {
		t.Fatalf("`lsh review %s --help` failed: %v\n%s", verb, err, usage)
	}
	flags := map[string]bool{"help": true, "h": true}
	for _, match := range namedContinuationUsageFlag.FindAllStringSubmatch(usage, -1) {
		flags[match[1]] = true
	}
	if len(flags) <= 2 {
		t.Fatalf("`lsh review %s --help` listed no flags; the usage parsing is stale:\n%s", verb, usage)
	}
	return flags
}

func TestEveryNamedReviewContinuationIsStructurallyReal(t *testing.T) {
	sites := collectNamedContinuationSites(t)
	if len(sites) < 15 {
		t.Fatalf("enumerated only %d named review continuations; the survey found far more, so the AST walk is broken", len(sites))
	}
	files := map[string]bool{}
	for _, site := range sites {
		files[site.file] = true
	}
	t.Logf("enumerated %d named review continuations across %d source files", len(sites), len(files))

	verbs := reviewDispatchableReviewVerbs(t)
	flagCache := map[string]map[string]bool{}
	checked := 0
	for _, site := range sites {
		if !verbs[site.verb] {
			t.Errorf("%s:%d names the continuation `lsh review %s`, but no such verb is dispatched (%q)", site.file, site.line, site.verb, site.literal)
			continue
		}
		if len(site.flags) == 0 {
			continue
		}
		defined, ok := flagCache[site.verb]
		if !ok {
			defined = namedContinuationVerbFlags(t, site.verb)
			flagCache[site.verb] = defined
		}
		for _, name := range site.flags {
			checked++
			if !defined[name] {
				t.Errorf("%s:%d names `lsh review %s --%s`, but that verb's FlagSet defines no --%s (%q)", site.file, site.line, site.verb, name, name, site.literal)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no named continuation carried a single --flag; the flag extraction is broken")
	}
	t.Logf("checked %d named flags against real FlagSets", checked)
}
