package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// A guard:population marker declares, on the line directly above an if,
// switch or return statement, which population of values that guard is meant
// to admit or reject. These tests check the markers' structure only: grammar,
// adjacency and family uniqueness. Whether a claim is true is left to review.

const guardMarkerHint = "guard:population"

var guardMarkerGrammar = regexp.MustCompile(`^guard:population\s+([a-z0-9-]+)\s+(too-tight|too-loose|fail-closed):\s*(\S.*)$`)

type guardMarkerScope struct {
	dir    string
	prefix string
}

var guardMarkerProductionScopes = []guardMarkerScope{
	{dir: ".", prefix: "internal/cli"},
	{dir: "../reviewtransaction", prefix: "internal/reviewtransaction"},
}

type guardMarkerDeclaration struct {
	file       string
	line       int
	family     string
	direction  string
	population string
}

type guardMarkerAnalysis struct {
	declarations []guardMarkerDeclaration
	problems     []string
}

type guardMarkerComment struct {
	line       int
	malformed  string
	family     string
	direction  string
	population string
	consumed   bool
}

func normalizeGuardMarkerComment(text string) string {
	text = strings.TrimPrefix(text, "//")
	text = strings.TrimPrefix(text, "/*")
	text = strings.TrimSuffix(text, "*/")
	return strings.TrimSpace(text)
}

func analyzeGuardMarkerSource(label string, source []byte) (guardMarkerAnalysis, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, label, source, parser.ParseComments)
	if err != nil {
		return guardMarkerAnalysis{}, err
	}

	markers := map[int]*guardMarkerComment{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			text := normalizeGuardMarkerComment(comment.Text)
			if !strings.Contains(text, guardMarkerHint) {
				continue
			}
			line := fset.Position(comment.End()).Line
			marker := &guardMarkerComment{line: line}
			if match := guardMarkerGrammar.FindStringSubmatch(text); match == nil {
				marker.malformed = fmt.Sprintf("%s:%d has a malformed guard-population declaration", label, line)
			} else {
				marker.family, marker.direction, marker.population = match[1], match[2], match[3]
			}
			markers[line] = marker
		}
	}

	var result guardMarkerAnalysis
	ast.Inspect(file, func(node ast.Node) bool {
		switch node.(type) {
		case *ast.IfStmt, *ast.SwitchStmt, *ast.ReturnStmt:
		default:
			return true
		}
		line := fset.Position(node.Pos()).Line
		marker, ok := markers[line-1]
		if !ok {
			return true
		}
		marker.consumed = true
		if marker.malformed != "" {
			result.problems = append(result.problems, marker.malformed)
			return true
		}
		result.declarations = append(result.declarations, guardMarkerDeclaration{
			file:       label,
			line:       line,
			family:     marker.family,
			direction:  marker.direction,
			population: marker.population,
		})
		return true
	})

	for _, marker := range markers {
		if marker.consumed {
			continue
		}
		if marker.malformed != "" {
			result.problems = append(result.problems, marker.malformed)
			continue
		}
		result.problems = append(result.problems, fmt.Sprintf("%s:%d guard-population declaration is not adjacent to an if, switch, or return guard node", label, marker.line))
	}
	return result, nil
}

func guardMarkerDuplicateFamilies(declarations []guardMarkerDeclaration) []string {
	var problems []string
	first := map[string]guardMarkerDeclaration{}
	for _, declaration := range declarations {
		earlier, seen := first[declaration.family]
		if !seen {
			first[declaration.family] = declaration
			continue
		}
		problems = append(problems, fmt.Sprintf("guard-population family %q is declared twice: %s:%d and %s:%d",
			declaration.family, earlier.file, earlier.line, declaration.file, declaration.line))
	}
	return problems
}

func analyzeGuardMarkerProduction(t *testing.T) guardMarkerAnalysis {
	t.Helper()
	var total guardMarkerAnalysis
	for _, scope := range guardMarkerProductionScopes {
		entries, err := os.ReadDir(scope.dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			source, err := os.ReadFile(filepath.Join(scope.dir, name))
			if err != nil {
				t.Fatal(err)
			}
			analysis, err := analyzeGuardMarkerSource(path.Join(scope.prefix, name), source)
			if err != nil {
				t.Fatalf("parse %s: %v", name, err)
			}
			total.declarations = append(total.declarations, analysis.declarations...)
			total.problems = append(total.problems, analysis.problems...)
		}
	}
	sort.Strings(total.problems)
	return total
}

func guardMarkerSourcePath(t *testing.T, label string) string {
	t.Helper()
	for _, scope := range guardMarkerProductionScopes {
		if rest, ok := strings.CutPrefix(label, scope.prefix+"/"); ok {
			return filepath.Join(scope.dir, rest)
		}
	}
	t.Fatalf("no production directory for %s", label)
	return ""
}

func TestGuardPopulationAnalyzerBindsOnlyAdjacentGuardNodes(t *testing.T) {
	valid := `package synthetic

func allowed(value int) bool {
	// guard:population synthetic-if too-tight: legitimate values are positive
	if value > 0 {
		return true
	}
	// guard:population synthetic-switch too-loose: legitimate values are small
	switch value {
	}
	// guard:population synthetic-return fail-closed: legitimate values are zero
	return value == 0
}
`
	analysis, err := analyzeGuardMarkerSource("synthetic/valid.go", []byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.problems) != 0 || len(analysis.declarations) != 3 {
		t.Fatalf("valid declarations were not bound: %+v", analysis)
	}
	got := analysis.declarations[2]
	if got.family != "synthetic-return" || got.direction != "fail-closed" || got.population != "legitimate values are zero" {
		t.Fatalf("declaration fields = %+v, want parsed family, direction, and claim", got)
	}

	invalid := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "above a function",
			source: `// guard:population arbitrary-if too-tight: this comment is not adjacent to a supported guard node
func f() {}
`,
			want: "not adjacent",
		},
		{
			name: "separated by a blank line",
			source: `func f(value bool) bool {
	// guard:population detached too-tight: a blank line breaks adjacency

	return value
}
`,
			want: "not adjacent",
		},
		{
			name: "above a non-guard statement",
			source: `func f() int {
	// guard:population assignment too-tight: an assignment is not a guard node
	value := 1
	return value
}
`,
			want: "not adjacent",
		},
		{
			name: "unknown direction",
			source: `func f(value bool) bool {
	// guard:population synthetic too-strict: the direction vocabulary is closed
	return value
}
`,
			want: "malformed",
		},
		{
			name: "missing claim",
			source: `func f(value bool) bool {
	// guard:population synthetic too-tight:
	return value
}
`,
			want: "malformed",
		},
		{
			name: "malformed and orphaned",
			source: `// guard:population Synthetic too-tight: family names are lowercase
func f() {}
`,
			want: "malformed",
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			analysis, err := analyzeGuardMarkerSource("synthetic/invalid.go", []byte("package synthetic\n\n"+tc.source))
			if err != nil {
				t.Fatal(err)
			}
			if len(analysis.declarations) != 0 || len(analysis.problems) != 1 || !strings.Contains(analysis.problems[0], tc.want) {
				t.Fatalf("invalid declaration did not fail closed with %q: %+v", tc.want, analysis)
			}
		})
	}
}

func TestGuardPopulationDuplicateFamiliesAreRejected(t *testing.T) {
	source := `package synthetic

func f(value int) bool {
	// guard:population shared-family too-tight: legitimate values are positive
	if value > 0 {
		return true
	}
	// guard:population shared-family too-loose: legitimate values are small
	return value < 10
}
`
	analysis, err := analyzeGuardMarkerSource("synthetic/duplicate.go", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	problems := guardMarkerDuplicateFamilies(analysis.declarations)
	if len(problems) != 1 || !strings.Contains(problems[0], `"shared-family" is declared twice`) {
		t.Fatalf("duplicate family problems = %v, want one duplicate report", problems)
	}
	if problems := guardMarkerDuplicateFamilies(analysis.declarations[:1]); len(problems) != 0 {
		t.Fatalf("single family reported as duplicate: %v", problems)
	}
}

func TestEveryGuardPopulationDeclarationIsAdjacentAndUnique(t *testing.T) {
	analysis := analyzeGuardMarkerProduction(t)
	for _, problem := range analysis.problems {
		t.Error(problem)
	}
	for _, problem := range guardMarkerDuplicateFamilies(analysis.declarations) {
		t.Error(problem)
	}
	if len(analysis.declarations) == 0 {
		t.Fatal("found no guard-population declarations; the production scan is not reading the scoped packages")
	}
}

func TestProductionGuardPopulationMarkersFailClosedWhenDetached(t *testing.T) {
	analysis := analyzeGuardMarkerProduction(t)
	for _, declaration := range analysis.declarations {
		source, err := os.ReadFile(guardMarkerSourcePath(t, declaration.file))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(source), "\n")
		markerIndex := declaration.line - 2

		detached := make([]string, 0, len(lines)+1)
		detached = append(detached, lines[:markerIndex+1]...)
		detached = append(detached, "")
		detached = append(detached, lines[markerIndex+1:]...)

		malformed := append([]string(nil), lines...)
		malformed[markerIndex] = strings.Replace(malformed[markerIndex], " "+declaration.direction+":", " bogus:", 1)

		mutations := []struct {
			name  string
			lines []string
		}{
			{name: "detached", lines: detached},
			{name: "malformed", lines: malformed},
		}
		for _, mutation := range mutations {
			mutated, err := analyzeGuardMarkerSource(declaration.file, []byte(strings.Join(mutation.lines, "\n")))
			if err != nil {
				t.Fatalf("parse %s mutation of %s: %v", mutation.name, declaration.file, err)
			}
			if len(mutated.problems) == 0 {
				t.Errorf("%s marker for family %q in %s was accepted", mutation.name, declaration.family, declaration.file)
			}
		}
	}
}
