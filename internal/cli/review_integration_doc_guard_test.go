package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// These guards keep docs/review-integration.md and the testing guide honest:
// every schema identity, command and payload path they promise has to be backed
// by production code, and every dual-mode command has to be classified.

// readReviewIntegrationDoc returns the published review integration document.
func readReviewIntegrationDoc(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../docs/review-integration.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// reviewIntegrationProductionSources returns the text of every production Go
// file in internal/cli and internal/reviewtransaction.
func reviewIntegrationProductionSources(t *testing.T) []string {
	t.Helper()
	var sources []string
	for _, dir := range []string{".", "../reviewtransaction"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := os.ReadFile(dir + "/" + name)
			if err != nil {
				t.Fatal(err)
			}
			sources = append(sources, string(data))
		}
	}
	return sources
}

// reviewCommandDispatchVerbs returns every verb the review facade dispatches.
func reviewCommandDispatchVerbs(t *testing.T) map[string]bool {
	t.Helper()
	source, err := os.ReadFile("review_facade.go")
	if err != nil {
		t.Fatal(err)
	}
	return reviewCommandDispatchVerbsFromSource(t, source)
}

// reviewCommandDispatchVerbsFromSource returns the verbs dispatched by the two
// facade switches of the given source.
func reviewCommandDispatchVerbsFromSource(t *testing.T, source []byte) map[string]bool {
	t.Helper()
	owners, err := reviewCommandDispatchOwners(source)
	if err != nil {
		t.Fatal(err)
	}
	verbs := make(map[string]bool, len(owners))
	for verb := range owners {
		verbs[verb] = true
	}
	return verbs
}

var reviewFacadeDispatchFunctions = []string{"runReviewCommandContext", "runReviewCommand"}

// reviewCommandDispatchOwners maps each dispatched verb to the facade function
// whose top-level `switch args[0]` owns it.
func reviewCommandDispatchOwners(source []byte) (map[string]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "review_facade.go", source, 0)
	if err != nil {
		return nil, err
	}
	owners := map[string]string{}
	seen := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !isReviewFacadeDispatchFunction(fn.Name.Name) {
			continue
		}
		name := fn.Name.Name
		if seen[name] {
			return nil, fmt.Errorf("review facade declares %s more than once", name)
		}
		seen[name] = true

		var switches []*ast.SwitchStmt
		for _, stmt := range fn.Body.List {
			if sw, ok := stmt.(*ast.SwitchStmt); ok && isFirstArgumentTag(sw.Tag) {
				switches = append(switches, sw)
			}
		}
		switch {
		case len(switches) > 1:
			return nil, fmt.Errorf("%s has more than one top-level review command dispatch switch", name)
		case len(switches) == 0:
			return nil, fmt.Errorf("%s has no top-level `switch args[0]` dispatch", name)
		}

		for _, stmt := range switches[0].Body.List {
			clause, ok := stmt.(*ast.CaseClause)
			if !ok {
				return nil, fmt.Errorf("%s dispatch switch contains %T instead of a case clause", name, stmt)
			}
			for _, expr := range clause.List {
				literal, ok := expr.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return nil, fmt.Errorf("%s dispatch case expression = %T, want string literal", name, expr)
				}
				verb, err := strconv.Unquote(literal.Value)
				if err != nil {
					return nil, fmt.Errorf("unquote %s dispatch case: %w", name, err)
				}
				if owner, taken := owners[verb]; taken {
					return nil, fmt.Errorf("review command %q dispatched by both %s and %s", verb, owner, name)
				}
				owners[verb] = name
			}
		}
	}
	for _, name := range reviewFacadeDispatchFunctions {
		if !seen[name] {
			return nil, fmt.Errorf("review_facade.go has no %s function", name)
		}
	}
	return owners, nil
}

func isReviewFacadeDispatchFunction(name string) bool {
	for _, candidate := range reviewFacadeDispatchFunctions {
		if name == candidate {
			return true
		}
	}
	return false
}

// isFirstArgumentTag reports whether a switch tag is exactly args[0].
func isFirstArgumentTag(tag ast.Expr) bool {
	index, ok := tag.(*ast.IndexExpr)
	if !ok {
		return false
	}
	base, ok := index.X.(*ast.Ident)
	if !ok || base.Name != "args" {
		return false
	}
	literal, ok := index.Index.(*ast.BasicLit)
	return ok && literal.Kind == token.INT && literal.Value == "0"
}

var (
	reviewSourceFuncLine        = regexp.MustCompile(`^func (\(\w+ \*?\w+\) )?(\w+)\(`)
	reviewNegotiationAssignment = regexp.MustCompile(`negotiated,\s*err\s*:?=\s*reviewIntegrationNegotiation\(`)
)

// reviewIntegrationNegotiationSites names, sorted, each production function of
// internal/cli that calls reviewIntegrationNegotiation (one entry per function).
func reviewIntegrationNegotiationSites(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var sites []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		currentFunc := ""
		for _, line := range strings.Split(string(data), "\n") {
			if match := reviewSourceFuncLine.FindStringSubmatch(line); match != nil {
				currentFunc = match[2]
				continue
			}
			if currentFunc != "" && reviewNegotiationAssignment.MatchString(line) {
				sites = append(sites, currentFunc)
				currentFunc = ""
			}
		}
	}
	sort.Strings(sites)
	return sites
}

// Mode-completeness vocabulary for commands that answer both unnegotiated and
// negotiated callers.
const (
	// reviewModeVacuous: the unnegotiated and negotiated results are the same value.
	reviewModeVacuous = "vacuous"
	// reviewModeExplicitRefusal: negotiated-only data is opt-in and refused without --contract.
	reviewModeExplicitRefusal = "explicit-refusal"
	// reviewModeHinted: the unnegotiated result carries an additive hint naming the negotiated rerun.
	reviewModeHinted = "hinted"
)

// reviewIntegrationModeCompletenessClassification classifies every function
// that calls reviewIntegrationNegotiation.
var reviewIntegrationModeCompletenessClassification = map[string]string{
	"runReviewFacadeStart":               reviewModeHinted,
	"runReviewFacadeValidateNonDeciding": reviewModeVacuous,
}

// reviewStructFieldGoType returns the Go type (stripped of *, [ and ]) of the
// field of structName whose JSON name is jsonName.
func reviewStructFieldGoType(t *testing.T, source, structName, jsonName string) (string, bool) {
	t.Helper()
	header := regexp.MustCompile(`(?m)^type ` + regexp.QuoteMeta(structName) + ` struct \{$`)
	loc := header.FindStringIndex(source)
	if loc == nil {
		t.Fatalf("struct %s not found in review_next_transition.go", structName)
	}
	field := regexp.MustCompile(`^\s*\w+\s+([\[\]\*\w.]+)\s+` + "`" + `json:"([a-z0-9_]+)`)
	for _, line := range strings.Split(source[loc[1]:], "\n") {
		if strings.HasPrefix(line, "}") {
			break
		}
		match := field.FindStringSubmatch(line)
		if match != nil && match[2] == jsonName {
			return strings.TrimLeft(match[1], "*[]"), true
		}
	}
	return "", false
}

// reviewSourceFunctionBody returns the source of a function from `func` to its
// closing brace, counting braces byte by byte.
func reviewSourceFunctionBody(t *testing.T, source, name string) string {
	t.Helper()
	header := regexp.MustCompile(`(?m)^func (\(\w+ \*?\w+\) )?` + regexp.QuoteMeta(name) + `\(`)
	loc := header.FindStringIndex(source)
	if loc == nil {
		t.Fatalf("function %s not found", name)
	}
	open := strings.IndexByte(source[loc[0]:], '{')
	if open < 0 {
		t.Fatalf("function %s has no body", name)
	}
	depth := 0
	for i := loc[0] + open; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[loc[0] : i+1]
			}
		}
	}
	t.Fatalf("function %s body never closes", name)
	return ""
}

// Guard A.
func TestEveryDocumentedSchemaIdentityIsImplemented(t *testing.T) {
	doc := readReviewIntegrationDoc(t)
	seen := map[string]bool{}
	var ids []string
	for _, match := range regexp.MustCompile(`\x60(lsh\.[a-z0-9.\-]+/v[0-9]+(?:\.[0-9]+)?)\x60`).FindAllStringSubmatch(doc, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			ids = append(ids, match[1])
		}
	}
	if len(ids) == 0 {
		t.Fatal("found no lsh.*/vN schema identifiers in docs/review-integration.md; the extraction regexp is stale")
	}
	sources := reviewIntegrationProductionSources(t)
	for _, id := range ids {
		emitted := false
		for _, source := range sources {
			if strings.Contains(source, id) {
				emitted = true
				break
			}
		}
		if !emitted {
			t.Errorf("docs/review-integration.md documents schema identity %q, but no production Go source under internal/cli or internal/reviewtransaction emits that literal", id)
		}
	}
}

// Guard B.
func TestEveryDocumentedReviewCommandIsReal(t *testing.T) {
	doc := readReviewIntegrationDoc(t)
	seen := map[string]bool{}
	var verbs []string
	for _, match := range regexp.MustCompile(`lsh review ([a-z][a-z-]*)`).FindAllStringSubmatch(doc, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			verbs = append(verbs, match[1])
		}
	}
	if len(verbs) == 0 {
		t.Fatal("found no `lsh review <verb>` commands in docs/review-integration.md; the extraction regexp is stale")
	}
	dispatched := reviewDispatchableReviewVerbs(t)
	for _, verb := range verbs {
		if !dispatched[verb] {
			t.Errorf("docs/review-integration.md requires `lsh review %s`, but no dispatch reaches it from the facade switches or the app pre-dispatch", verb)
		}
	}
}

// Guard D.
func TestEveryTestingGuideTransitionFieldIsEmitted(t *testing.T) {
	guide, err := os.ReadFile("../../docs/testing/organic-review-testing-guide.md")
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile(`\x60(next_transition(?:\.[a-z_]+)+)\x60`).FindAllStringSubmatch(string(guide), -1)
	if len(matches) == 0 {
		t.Fatal("found no backtick-quoted next_transition field paths in the testing guide; the extraction regexp is stale")
	}
	source, err := os.ReadFile("review_next_transition.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range matches {
		path := match[1]
		structName := "ReviewNextTransition"
		for _, segment := range strings.Split(path, ".")[1:] {
			goType, ok := reviewStructFieldGoType(t, string(source), structName, segment)
			if !ok {
				t.Errorf("the testing guide points a tester at %q, but %s carries no %q JSON field", path, structName, segment)
				break
			}
			structName = goType
		}
	}
}

func TestReviewCommandDispatchVerbsReadsMultilineGroupedCases(t *testing.T) {
	source := []byte("package cli\n" +
		"\n" +
		"func runReviewCommandContext(args []string) {\n" +
		"\tswitch args[0] {\n" +
		"\tcase \"context-first\",\n" +
		"\t\t\"context-second\":\n" +
		"\t\tswitch ignored {\n" +
		"\t\tcase \"nested\":\n" +
		"\t\t}\n" +
		"\t}\n" +
		"}\n" +
		"\n" +
		"func runReviewCommand(args []string) {\n" +
		"\tswitch args[0] {\n" +
		"\tcase \"command-first\",\n" +
		"\t\t\"command-second\":\n" +
		"\t}\n" +
		"}\n" +
		"\n" +
		"func unrelated(args []string) {\n" +
		"\tswitch args[0] {\n" +
		"\tcase \"unrelated\":\n" +
		"\t}\n" +
		"}\n")
	verbs := reviewCommandDispatchVerbsFromSource(t, source)
	for _, verb := range []string{"context-first", "context-second", "command-first", "command-second"} {
		if !verbs[verb] {
			t.Errorf("multiline grouped dispatch omitted %q: %v", verb, verbs)
		}
	}
	if len(verbs) != 4 || verbs["nested"] || verbs["unrelated"] {
		t.Fatalf("multiline dispatch extraction escaped its two facade switches: %v", verbs)
	}
}

func TestReviewCommandDispatchVerbsRejectsDuplicateFacadeVerb(t *testing.T) {
	source := []byte("package cli\n" +
		"\n" +
		"func runReviewCommandContext(args []string) {\n" +
		"\tswitch args[0] {\n" +
		"\tcase \"duplicate\":\n" +
		"\t}\n" +
		"}\n" +
		"\n" +
		"func runReviewCommand(args []string) {\n" +
		"\tswitch args[0] {\n" +
		"\tcase \"duplicate\":\n" +
		"\t}\n" +
		"}\n")
	_, err := reviewCommandDispatchOwners(source)
	if err == nil || !strings.Contains(err.Error(), `review command "duplicate" dispatched by both runReviewCommandContext and runReviewCommand`) {
		t.Fatalf("duplicate dispatch error = %v", err)
	}
}

// Guard C: enumeration.
func TestReviewIntegrationDualModeCommandsAreClassified(t *testing.T) {
	sites := reviewIntegrationNegotiationSites(t)
	if len(sites) == 0 {
		t.Fatal("found no reviewIntegrationNegotiation(...) call sites under internal/cli; the extraction is stale")
	}
	calling := map[string]bool{}
	for _, site := range sites {
		calling[site] = true
		if _, ok := reviewIntegrationModeCompletenessClassification[site]; !ok {
			t.Errorf("%s calls reviewIntegrationNegotiation but has no mode-completeness classification; classify it in reviewIntegrationModeCompletenessClassification", site)
		}
	}
	names := make([]string, 0, len(reviewIntegrationModeCompletenessClassification))
	for name := range reviewIntegrationModeCompletenessClassification {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !calling[name] {
			t.Errorf("reviewIntegrationModeCompletenessClassification names %s, but it no longer calls reviewIntegrationNegotiation", name)
		}
	}
}

// Guard C: evidence for the vacuous classification.
func TestReviewIntegrationVacuousModeClassificationIsProvenBySource(t *testing.T) {
	operations := []struct{ operation, fn string }{
		{operation: "ReviewIntegrationOperationValidate", fn: "runReviewFacadeValidateNonDeciding"},
	}
	source, err := os.ReadFile("review_facade.go")
	if err != nil {
		t.Fatal(err)
	}
	encode := regexp.MustCompile(`encodeReviewIntegrationOperation\(stdout, (?:negotiated|true), (ReviewIntegrationOperation\w+), (\w+), (\w+)(?:, (?:\*?\w+|""))?\)`)
	identical := map[string]bool{}
	matches := encode.FindAllStringSubmatch(string(source), -1)
	for _, match := range matches {
		operation, same := match[1], match[2] == match[3]
		if previous, seen := identical[operation]; seen && previous != same {
			t.Fatalf("%s has inconsistent encodeReviewIntegrationOperation call sites: one passes identical legacy/public arguments and another does not", operation)
		}
		identical[operation] = same
	}
	if len(matches) == 0 {
		t.Fatal("found no encodeReviewIntegrationOperation(...) call sites; the extraction regexp is stale")
	}
	for _, row := range operations {
		same, seen := identical[row.operation]
		if !seen {
			t.Fatalf("expected %s to be emitted via encodeReviewIntegrationOperation, but no call site was found", row.operation)
		}
		classification := reviewIntegrationModeCompletenessClassification[row.fn]
		switch classification {
		case reviewModeVacuous:
			if !same {
				t.Errorf("%s is classified %q, but its encodeReviewIntegrationOperation call passes different legacy/public arguments; the negotiated form now carries data the unnegotiated form lacks, so the classification is stale", row.fn, classification)
			}
		case reviewModeExplicitRefusal, reviewModeHinted:
			if same {
				t.Errorf("%s is classified %q, but its encodeReviewIntegrationOperation call passes the identical legacy/public argument; there is no longer a data gap to refuse or hint about, so the classification is stale", row.fn, classification)
			}
		}
	}
}

// Guard C: evidence for the non-vacuous classifications.
func TestReviewIntegrationNonVacuousModeClassificationsAreEvidenced(t *testing.T) {
	cases := []struct{ fn, file, evidence string }{
		{fn: "runReviewFacadeStart", file: "review_facade.go", evidence: "runReviewFacadeCompactAtomicStart(ctx, root, request)"},
	}
	for _, tc := range cases {
		t.Run(tc.fn, func(t *testing.T) {
			if reviewIntegrationModeCompletenessClassification[tc.fn] == reviewModeVacuous {
				t.Fatalf("test case %s is stale: it is now classified vacuous, drop it from this table", tc.fn)
			}
			source, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			body := reviewSourceFunctionBody(t, string(source), tc.fn)
			if !strings.Contains(body, tc.evidence) {
				t.Errorf("%s no longer references %q; its mode-completeness classification is unproven", tc.fn, tc.evidence)
			}
			if tc.fn != "runReviewFacadeStart" {
				return
			}
			lineageSource, err := os.ReadFile("review_facade_new_lineage.go")
			if err != nil {
				t.Fatal(err)
			}
			atomic := reviewSourceFunctionBody(t, string(lineageSource), "runReviewFacadeCompactAtomicStart")
			if !strings.Contains(atomic, "store.CreateOrReplayAtomicStart(ctx, request)") {
				t.Error("compact atomic START boundary no longer calls CreateOrReplayAtomicStart")
			}
			for _, creator := range []string{"reviewtransaction.AuthoritativeStore(", "reviewtransaction.NewLineageAuthorityStore("} {
				for _, scanned := range []string{body, atomic} {
					if strings.Contains(scanned, creator) {
						t.Errorf("shipped START can reach retired authority creator %q", creator)
					}
				}
			}
		})
	}
}
