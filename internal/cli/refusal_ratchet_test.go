package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestRefusalRatchetVocabularyMatchesBenchClassifier(t *testing.T) {
	// bench is its own Go module, so its classifier is parsed rather than imported.
	source, err := os.ReadFile(filepath.Join("..", "..", "bench", "classify.go"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "classify.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	benchShapes := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		decl, ok := node.(*ast.GenDecl)
		if !ok || decl.Tok != token.CONST {
			return true
		}
		for _, spec := range decl.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
				continue
			}
			if !strings.HasPrefix(value.Names[0].Name, "ByDesign") {
				continue
			}
			literal, ok := value.Values[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			shape, err := strconv.Unquote(literal.Value)
			if err != nil {
				continue
			}
			benchShapes[shape] = true
		}
		return true
	})
	if len(benchShapes) == 0 {
		t.Fatal("extracted no ByDesign* string constants from bench/classify.go; the extraction is stale")
	}
	for _, shape := range sortedRefusalKeys(benchShapes) {
		if !refusalByDesignShapes[shape] {
			t.Errorf("bench vocabulary has shape %q; the ratchet vocabulary does not -- the taxonomy has forked", shape)
		}
	}
	for _, shape := range sortedRefusalKeys(refusalByDesignShapes) {
		if !benchShapes[shape] {
			t.Errorf("ratchet vocabulary has shape %q; bench/classify.go does not -- the taxonomy has forked", shape)
		}
	}
}

func sortedRefusalKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

const refusalSyntheticConstructorHeader = "package synthetic\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n)\n\nfunc use(err error) error { return err }\n\n"

func TestRefusalRatchetClassifiesSyntheticSites(t *testing.T) {
	analyze := func(t *testing.T, body string) refusalAnalysis {
		t.Helper()
		return analyzeSyntheticRefusals(t, refusalSyntheticConstructorHeader+body)
	}

	t.Run("bare refusal is a violation naming its exact site", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\treturn errors.New(\"stuck with no exit named\")\n}\n")
		if len(got.problems) != 0 {
			t.Fatalf("unexpected problems: %v", got.problems)
		}
		if len(got.violations) != 1 {
			t.Fatalf("want 1 violation, got %d", len(got.violations))
		}
		site := got.violations[0]
		if site.message != "stuck with no exit named" || site.line == 0 || site.file == "" {
			t.Fatalf("violation does not name its site: %+v", site)
		}
	})

	t.Run("naming a lsh continuation satisfies", func(t *testing.T) {
		got := analyze(t, "func f(l string) error {\n\treturn fmt.Errorf(\"blocked: run `lsh review reopen-results --lineage %s`\", l)\n}\n")
		if len(got.violations) != 0 || got.satisfiedNamed != 1 {
			t.Fatalf("want 1 named satisfaction and no violations, got %+v", got)
		}
	})

	t.Run("valid by-design marker satisfies, above or trailing", func(t *testing.T) {
		got := analyze(t, "func f() error {\n"+
			"\t// refusal:by-design operator-knowledge: only the operator knows where the checkout is\n"+
			"\treturn errors.New(\"no checkout path given\")\n"+
			"}\n"+
			"func g() error {\n"+
			"\treturn errors.New(\"edit the conflicted file first\") // refusal:by-design world-action: the exit is an edit, not a command\n"+
			"}\n")
		if len(got.problems) != 0 {
			t.Fatalf("unexpected problems: %v", got.problems)
		}
		if len(got.violations) != 0 || got.satisfiedAnnotated != 2 {
			t.Fatalf("want 2 annotated satisfactions and no violations, got %+v", got)
		}
	})

	t.Run("unknown shape is a vocabulary error, never a pass", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\t// refusal:by-design because-reasons: trust me\n\treturn errors.New(\"stuck\")\n}\n")
		if len(got.problems) != 1 || !strings.Contains(got.problems[0], "because-reasons") || !strings.Contains(got.problems[0], "operator-knowledge") {
			t.Fatalf("want one vocabulary error naming the bogus shape and the closed vocabulary, got %+v", got)
		}
		if got.satisfiedAnnotated != 0 {
			t.Fatal("a bogus shape must never satisfy the ratchet")
		}
	})

	t.Run("marker plus named continuation is contradictory", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\t// refusal:by-design human-authority: a maintainer must decide\n\treturn errors.New(\"blocked: run lsh review status --next-transition\")\n}\n")
		if len(got.problems) != 1 || !strings.Contains(got.problems[0], "contradictory") {
			t.Fatalf("want one contradictory-claims error, got %+v", got)
		}
	})

	t.Run("malformed marker attempt is an error, never silence", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\t// refusal:by-design somebody said this is fine\n\treturn errors.New(\"stuck\")\n}\n")
		if len(got.problems) != 1 || !strings.Contains(got.problems[0], "malformed") {
			t.Fatalf("want one malformed-marker error, got %+v", got)
		}
	})

	t.Run("orphaned marker attempt is an error", func(t *testing.T) {
		got := analyze(t, "// refusal:by-design world-action: attached to nothing\n\nfunc f() error {\n\treturn nil\n}\n")
		if len(got.problems) != 1 || !strings.Contains(got.problems[0], "no refusal-origin site") {
			t.Fatalf("want one orphaned-marker error, got %+v", got)
		}
	})

	t.Run("wrap sites are exempt propagation, not origins", func(t *testing.T) {
		got := analyze(t, "func f(p string, err error) error {\n\treturn fmt.Errorf(\"open %s: %w\", p, err)\n}\n")
		if len(got.violations) != 0 || got.exemptWraps != 1 {
			t.Fatalf("want 1 exempt wrap and no violations, got %+v", got)
		}
	})

	t.Run("marker on a wrap site is an error: it exempts nothing", func(t *testing.T) {
		got := analyze(t, "func f(err error) error {\n\t// refusal:by-design world-action: this site is plumbing\n\treturn fmt.Errorf(\"load: %w\", err)\n}\n")
		if len(got.problems) != 1 || !strings.Contains(got.problems[0], "propagation") {
			t.Fatalf("want one marker-on-propagation error, got %+v", got)
		}
	})

	t.Run("dynamic message is counted unanalyzable, not judged", func(t *testing.T) {
		got := analyze(t, "func f(msg string) error {\n\treturn errors.New(msg)\n}\n")
		if len(got.violations) != 0 || len(got.unanalyzable) != 1 {
			t.Fatalf("want 1 unanalyzable site and no violations, got %+v", got)
		}
	})

	t.Run("concatenated literals are analyzed as one message", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\treturn errors.New(\"blocked: run \" + \"lsh review status\")\n}\n")
		if got.satisfiedNamed != 1 || len(got.violations) != 0 {
			t.Fatalf("want the concatenated name to satisfy, got %+v", got)
		}
	})

	t.Run("sentinel var declarations are origins too", func(t *testing.T) {
		got := analyze(t, "var errStuck = errors.New(\"sentinel with no exit named\")\n")
		if len(got.violations) != 1 {
			t.Fatalf("want the sentinel to be a violation, got %+v", got)
		}
	})
}

const refusalSyntheticErrorMethodHeader = "package synthetic\n\nimport \"fmt\"\n\nvar _ = fmt.Sprintf\n\ntype fetchRequired struct{ remote string }\n\n"

func TestRefusalRatchetAnalyzesRefusalsReturnedAsStrings(t *testing.T) {
	analyze := func(t *testing.T, body string) refusalAnalysis {
		t.Helper()
		return analyzeSyntheticRefusals(t, refusalSyntheticErrorMethodHeader+body)
	}
	const sentence = "advertised base commit is not available locally; fetch before validation"

	t.Run("a returned refusal with no exit is a violation naming its site", func(t *testing.T) {
		got := analyze(t, "func (err *fetchRequired) Error() string {\n\treturn \""+sentence+"\"\n}\n")
		if len(got.problems) != 0 {
			t.Fatalf("unexpected problems: %v", got.problems)
		}
		if len(got.violations) != 1 {
			t.Fatalf("want the returned refusal to be a violation, got %+v", got)
		}
		site := got.violations[0]
		if site.message != sentence {
			t.Fatalf("violation message = %q", site.message)
		}
		if site.constructor != "Error() string" || site.line == 0 {
			t.Fatalf("violation does not name the shape that produced it: %+v", site)
		}
	})

	t.Run("a returned refusal that names its continuation satisfies", func(t *testing.T) {
		got := analyze(t, "func (err *fetchRequired) Error() string {\n\treturn \"blocked: run `lsh review status` first\"\n}\n")
		if len(got.violations) != 0 || got.satisfiedNamed != 1 {
			t.Fatalf("want 1 named satisfaction and no violations, got %+v", got)
		}
	})

	t.Run("a returned refusal accepts the by-design marker", func(t *testing.T) {
		got := analyze(t, "func (err *fetchRequired) Error() string {\n"+
			"\t// refusal:by-design world-action: the exit is a fetch, not a command this product owns\n"+
			"\treturn \"advertised base commit is not available locally\"\n}\n")
		if len(got.problems) != 0 {
			t.Fatalf("unexpected problems: %v", got.problems)
		}
		if len(got.violations) != 0 || got.satisfiedAnnotated != 1 {
			t.Fatalf("want 1 annotated satisfaction and no violations, got %+v", got)
		}
	})

	t.Run("a runtime-built returned message is unanalyzable, not judged", func(t *testing.T) {
		got := analyze(t, "func (err *fetchRequired) Error() string {\n\treturn fmt.Sprintf(\"fetch %s first\", err.remote)\n}\n")
		if len(got.violations) != 0 || len(got.unanalyzable) != 1 {
			t.Fatalf("want 1 unanalyzable site and no violations, got %+v", got)
		}
	})

	t.Run("an ordinary string-returning helper is not a refusal", func(t *testing.T) {
		got := analyze(t, "func lensLabel() string {\n\treturn \"Review CAPTURE-RESULT\"\n}\n")
		if len(got.violations) != 0 || len(got.unanalyzable) != 0 {
			t.Fatalf("a plain label must not be classified as a refusal, got %+v", got)
		}
	})
}

const refusalSyntheticHelperHeader = "package synthetic\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n)\n\nvar _ = errors.New\n\n" +
	"func exitGuidance() string {\n\treturn \"; exit receipt-driven review with " + "`lsh review mode disable --scope clone`" + "\"\n}\n\n"

func TestRefusalRatchetAnalyzesGuidanceComposedFromHelpers(t *testing.T) {
	analyze := func(t *testing.T, body string) refusalAnalysis {
		t.Helper()
		return analyzeSyntheticRefusals(t, refusalSyntheticHelperHeader+body)
	}

	t.Run("guidance behind a helper still names the continuation", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\treturn fmt.Errorf(\"the active runtime is not eligible for immutable receipt review%s\", exitGuidance())\n}\n")
		if len(got.problems) != 0 {
			t.Fatalf("unexpected problems: %v", got.problems)
		}
		if len(got.violations) != 0 || got.satisfiedNamed != 1 {
			t.Fatalf("want the helper-supplied command to satisfy, got %+v", got)
		}
	})

	t.Run("a named string constant is composed in too", func(t *testing.T) {
		got := analyze(t, "const freshReview = \"start a new one with `lsh review start`\"\n\n"+
			"func f() error {\n\treturn fmt.Errorf(\"review scope changed: %s\", freshReview)\n}\n")
		if len(got.violations) != 0 || got.satisfiedNamed != 1 {
			t.Fatalf("want the constant-supplied command to satisfy, got %+v", got)
		}
	})

	t.Run("a by-design marker plus helper-supplied guidance is not contradictory", func(t *testing.T) {
		got := analyze(t, "func f() error {\n"+
			"\t// refusal:by-design world-action: runtimes outside the fixed policy cannot receive immutable review authority\n"+
			"\treturn fmt.Errorf(\"the active runtime is not eligible for immutable receipt review%s\", exitGuidance())\n}\n")
		if len(got.problems) != 0 {
			t.Fatalf("a shared exit appended by a helper is not the site's own claim: %v", got.problems)
		}
		if len(got.violations) != 0 || got.satisfiedAnnotated != 1 {
			t.Fatalf("want 1 annotated satisfaction and no violations, got %+v", got)
		}
	})

	t.Run("a by-design marker plus a command the author wrote is still contradictory", func(t *testing.T) {
		got := analyze(t, "func f() error {\n\t// refusal:by-design human-authority: a maintainer must decide\n\treturn errors.New(\"blocked: run lsh review status --next-transition\")\n}\n")
		if len(got.problems) != 1 || !strings.Contains(got.problems[0], "contradictory") {
			t.Fatalf("want one contradictory-claims error, got %+v", got)
		}
	})
}

const refusalSyntheticFieldHeader = "package synthetic\n\ntype bridge struct {\n\tRelevant bool\n\tReason   string\n\tLabel    string\n}\n\n"

func TestRefusalRatchetReportsFieldCarriedRefusals(t *testing.T) {
	analyze := func(t *testing.T, body string) refusalAnalysis {
		t.Helper()
		return analyzeSyntheticRefusals(t, refusalSyntheticFieldHeader+body)
	}
	const sentence = "no eligible path-bound compact authority found"

	t.Run("a reason field with no exit is collected", func(t *testing.T) {
		got := analyze(t, "func f() bridge {\n\treturn bridge{Relevant: true, Reason: \""+sentence+"\"}\n}\n")
		if len(got.fieldViolations) != 1 {
			t.Fatalf("want the reason field collected, got %+v", got)
		}
		if got.fieldViolations[0].message != sentence {
			t.Fatalf("field site does not carry its sentence: %+v", got.fieldViolations[0])
		}
	})

	t.Run("a reason field that names its exit is satisfied, constant included", func(t *testing.T) {
		got := analyze(t, "const freshReview = \"run `lsh review start`\"\n\n"+
			"func f() bridge {\n\treturn bridge{Reason: \"scope changed; \" + freshReview}\n}\n")
		if len(got.fieldViolations) != 0 || got.fieldSatisfied != 1 {
			t.Fatalf("want 1 satisfied field and no violations, got %+v", got)
		}
	})

	t.Run("fields outside the closed carrier set are never refusals", func(t *testing.T) {
		got := analyze(t, "func f() bridge {\n\treturn bridge{Label: \"Review CAPTURE-RESULT\"}\n}\n")
		if len(got.fieldViolations) != 0 || got.fieldSatisfied != 0 {
			t.Fatalf("a label field must not be classified as a refusal, got %+v", got)
		}
	})

	t.Run("a reason field is never mistaken for an enforced baseline site", func(t *testing.T) {
		got := analyze(t, "func f() bridge {\n\treturn bridge{Reason: \""+sentence+"\"}\n}\n")
		if len(got.violations) != 0 || len(got.analyzed) != 0 {
			t.Fatalf("field carriers must stay out of the enforced set, got %+v", got)
		}
	})
}

func TestRefusalRatchetReportsStaleBaselineEntries(t *testing.T) {
	const file = "internal/reviewtransaction/gate.go"
	fixed := file + "\t" + `"a refusal that now names its exit"`
	gone := file + "\t" + `"advertised base commit is not available locally; fetch before validation"`
	live := file + "\t" + `"a refusal still frozen"`

	analyzed := map[string]bool{fixed: true, live: true}
	current := map[string]refusalSite{live: {file: file, message: "a refusal still frozen"}}

	absent, resolved := classifyRefusalBaselineDrift([]string{fixed, gone, live, ""}, analyzed, current)
	if len(absent) != 1 || absent[0] != gone {
		t.Fatalf("an entry matching no analyzed site must be reported as absent, got %+v", absent)
	}
	if len(resolved) != 1 || resolved[0] != fixed {
		t.Fatalf("an entry whose site is analyzed and fixed must be reported as resolved, got %+v", resolved)
	}
	if len(absent)+len(resolved) != 2 {
		t.Fatalf("a still-violating entry must not drift at all: %+v", append(absent, resolved...))
	}
}

func TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign(t *testing.T) {
	analysis := analyzeProductionRefusals(t)

	total := len(analysis.violations) + analysis.satisfiedNamed + analysis.satisfiedAnnotated + analysis.exemptWraps + len(analysis.unanalyzable)
	if total < 1000 {
		t.Fatalf("enumerated only %d error-constructor sites; the survey found ~2,500, so the walk is broken", total)
	}
	t.Logf("sites: %d total = %d violations + %d named + %d annotated + %d exempt wraps + %d unanalyzable",
		total, len(analysis.violations), analysis.satisfiedNamed, analysis.satisfiedAnnotated, analysis.exemptWraps, len(analysis.unanalyzable))
	for _, site := range analysis.unanalyzable {
		t.Logf("unanalyzable (runtime-built message, out of scope by construction): %s:%d %s", site.file, site.line, site.constructor)
	}

	defer reportFieldCarriedRefusals(t, analysis)

	for _, problem := range analysis.problems {
		t.Error(problem)
	}
	if t.Failed() {
		return
	}

	current := map[string]refusalSite{}
	for _, site := range analysis.violations {
		current[site.key()] = site
	}

	if os.Getenv(refusalRatchetUpdateEnv) == "1" {
		if err := writeRefusalBaseline(current); err != nil {
			t.Fatal(err)
		}
		t.Logf("baseline updated: %d entries", len(current))
		return
	}

	lines, baseline, err := readRefusalBaseline()
	if err != nil {
		t.Fatalf("missing baseline %s -- run: LSH_REFUSAL_RATCHET_UPDATE=1 go test ./internal/cli -run TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign -count=1 (%v)", refusalBaselinePath, err)
	}

	var fresh []string
	for key := range current {
		if !baseline[key] {
			fresh = append(fresh, key)
		}
	}
	sort.Strings(fresh)
	for _, key := range fresh {
		site := current[key]
		t.Errorf("NEW refusal with no named resolution: %s:%d %s(%q)\n"+
			"  Either name the runnable continuation in the message (`lsh ...`),\n"+
			"  or, if no command can honestly exist here, annotate the site:\n"+
			"    // refusal:by-design <operator-knowledge|world-action|human-authority>: <why>",
			site.file, site.line, site.constructor, site.message)
	}

	absent, resolved := classifyRefusalBaselineDrift(lines, analysis.analyzed, current)
	for _, key := range absent {
		moved := ""
		if analysis.fieldCarried[key] {
			moved = "\n  This exact sentence is now carried by a refusal-explanation STRUCT FIELD in the\n  same file. It did not get fixed; it changed carrier."
		}
		t.Errorf("STALE baseline entry matches no analyzed refusal site: %s%s\n"+
			"  A frozen entry that matches nothing has exactly two causes and they are opposites.\n"+
			"  If the refusal was removed, reworded, or now names its exit, shrink the baseline:\n"+
			"    LSH_REFUSAL_RATCHET_UPDATE=1 go test ./internal/cli -run "+refusalRatchetTestName+" -count=1\n"+
			"  If instead it moved into a shape this analyzer cannot see -- a runtime-built\n"+
			"  message, a stream write, a carrier outside the covered set -- then it left\n"+
			"  coverage without anyone deciding to stop governing it (#3471). Put it back in an\n"+
			"  analyzable shape rather than deleting the entry.",
			key, moved)
	}
	for _, key := range resolved {
		t.Logf("baselined refusal now names a resolution or is annotated: %s", key)
	}
	if len(resolved) > 0 {
		t.Logf("      Tighten the baseline with: LSH_REFUSAL_RATCHET_UPDATE=1 go test ./internal/cli -run %s -count=1", refusalRatchetTestName)
	}
}
