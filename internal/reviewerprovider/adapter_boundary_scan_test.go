package reviewerprovider

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// classifiedReviewerAdapters is the closed map of adapter files to the type
// each one must declare and implement Review on.
var classifiedReviewerAdapters = map[string]string{
	"claude_adapter.go": "ClaudeAdapter",
}

var adapterLifecycleRootSubstrings = []string{
	"os.Getwd(",
	"os.Chdir(",
	"filepath.Abs(",
	"filepath.EvalSymlinks(",
	"--cwd",
	"repository_context",
}

var adapterForbiddenImportFragments = []string{
	"json",
	"parser",
	"/internal/cli",
	"/internal/reviewtransaction",
}

var adapterForbiddenIdentifiers = map[string]bool{
	"AdmitArtifact":                  true,
	"ArtifactAdmission":              true,
	"ArtifactAdmissionRequest":       true,
	"ArtifactSubject":                true,
	"CaptureAdmittedReviewerResult":  true,
	"CanonicalizeReviewerResult":     true,
	"CorrectionPlan":                 true,
	"DiscoverReviewerContextLevel":   true,
	"ExtractBoundedSingleJSONObject": true,
	"FrozenCandidateContext":         true,
	"LensContextEmission":            true,
	"MaxEvidenceEntries":             true,
	"MaxFrozenCandidateDiffBytes":    true,
	"NewInvocation":                  true,
	"PublishLensContextEmission":     true,
	"ReviewerContextLevel":           true,
	"ReviewerResult":                 true,
	"ReviewerResultSchema":           true,
	"TargetedValidationRequest":      true,
	"ValidateReviewerResult":         true,
	"reviewLensContextBinding":       true,
	"reviewResultArtifactLimit":      true,
}

var adapterForbiddenJSONFields = map[string]bool{
	"lineage":            true,
	"target":             true,
	"lens":               true,
	"order":              true,
	"revision":           true,
	"repository_context": true,
	"subject_hash":       true,
}

// readProductionSources loads every non-test Go file of the package directory.
func readProductionSources(t *testing.T) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string][]byte{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = data
	}
	return sources
}

// isAdapterImplementation treats a file as an adapter when its name says so,
// when it cannot be parsed, or when it declares a Review method.
func isAdapterImplementation(file string, source []byte) bool {
	if strings.HasSuffix(file, "_adapter.go") {
		return true
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, 0)
	if err != nil {
		return true
	}
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv != nil && fn.Name.Name == "Review" {
			return true
		}
	}
	return false
}

func receiverTypeName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) != 1 {
		return ""
	}
	expr := recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

func classificationValid(source []byte, typeName string) error {
	parsed, err := parser.ParseFile(token.NewFileSet(), "adapter.go", source, 0)
	if err != nil {
		return fmt.Errorf("does not parse: %w", err)
	}
	declared, reviewMethod := false, false
	for _, decl := range parsed.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == typeName {
					declared = true
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil && d.Name.Name == "Review" && receiverTypeName(d.Recv) == typeName {
				reviewMethod = true
			}
		}
	}
	if !declared {
		return fmt.Errorf("does not declare classified type %s", typeName)
	}
	if !reviewMethod {
		return fmt.Errorf("does not implement Review on classified type %s", typeName)
	}
	return nil
}

func inventoryViolations(sources map[string][]byte) []string {
	var violations []string
	for file, source := range sources {
		if _, classified := classifiedReviewerAdapters[file]; classified {
			continue
		}
		if isAdapterImplementation(file, source) {
			violations = append(violations, "unclassified adapter implementation "+file)
		}
	}
	for file, typeName := range classifiedReviewerAdapters {
		source, ok := sources[file]
		if !ok {
			violations = append(violations, "classified adapter implementation is missing "+file)
			continue
		}
		if err := classificationValid(source, typeName); err != nil {
			violations = append(violations, file+" "+err.Error())
		}
	}
	sort.Strings(violations)
	return violations
}

// isPromptCall matches any call of a method or function selected as Prompt.
func isPromptCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Prompt"
}

func sourceViolations(file string, source []byte) []string {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, 0)
	if err != nil {
		return []string{fmt.Sprintf("parse %s: %v", file, err)}
	}

	found := map[string]bool{}
	text := string(source)
	for _, fragment := range adapterLifecycleRootSubstrings {
		if strings.Contains(text, fragment) {
			found["resolves lifecycle root material"] = true
		}
	}

	for _, imp := range parsed.Imports {
		path := strings.Trim(imp.Path.Value, "\"")
		for _, fragment := range adapterForbiddenImportFragments {
			if strings.Contains(path, fragment) {
				found["imports provider-owned review semantics"] = true
			}
		}
	}

	promptAliases := map[string]bool{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		assign, ok := node.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		if !isPromptCall(assign.Rhs[0]) {
			return true
		}
		if ident, ok := assign.Lhs[0].(*ast.Ident); ok {
			promptAliases[ident.Name] = true
		}
		return true
	})

	ast.Inspect(parsed, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Ident:
			if adapterForbiddenIdentifiers[n.Name] {
				found["uses provider-owned identifier "+n.Name] = true
			}
		case *ast.Field:
			if n.Tag == nil {
				break
			}
			tag, err := strconv.Unquote(n.Tag.Value)
			if err != nil {
				break
			}
			jsonName, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			if adapterForbiddenJSONFields[jsonName] {
				found["declares reviewer binding field "+jsonName] = true
			}
		case *ast.BasicLit:
			if n.Kind != token.STRING {
				break
			}
			value, err := strconv.Unquote(n.Value)
			if err != nil {
				break
			}
			if strings.Contains(value, "LSH_REVIEW_") || strings.Contains(value, "subject_hash") {
				found["contains provider prompt text"] = true
			}
		case *ast.CallExpr:
			fn, ok := n.Fun.(*ast.Ident)
			if !ok || fn.Name != "len" || len(n.Args) != 1 {
				break
			}
			arg := n.Args[0]
			if isPromptCall(arg) {
				found["measures adapter bytes"] = true
			} else if ident, ok := arg.(*ast.Ident); ok && promptAliases[ident.Name] {
				found["measures adapter bytes"] = true
			}
		case *ast.ForStmt, *ast.RangeStmt:
			found["contains a loop"] = true
		}
		return true
	})

	violations := make([]string, 0, len(found))
	for message := range found {
		violations = append(violations, message)
	}
	sort.Strings(violations)
	return violations
}

func TestAdapterMinimalityGuard(t *testing.T) {
	sources := readProductionSources(t)
	for _, violation := range inventoryViolations(sources) {
		t.Error(violation)
	}
	files := make([]string, 0, len(classifiedReviewerAdapters))
	for file := range classifiedReviewerAdapters {
		files = append(files, file)
	}
	sort.Strings(files)
	for _, file := range files {
		for _, violation := range sourceViolations(file, sources[file]) {
			t.Error(violation)
		}
	}
}

func TestReviewerAdapterGuardDetectsSemanticOwnership(t *testing.T) {
	source := strings.Join([]string{
		"package reviewerprovider",
		"",
		"import (",
		"  \"encoding/json\"",
		"  \"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction\"",
		")",
		"type binding struct { SubjectHash string `json:\"subject_hash\"` }",
		"func (adapter *BadAdapter) Review(ctx context.Context, invocation Invocation) ([]byte, error) {",
		"  _ = json.Valid(nil)",
		"  _ = reviewtransaction.ReviewerResultSchema",
		"  _ = AdmitArtifact",
		"  _ = CaptureAdmittedReviewerResult",
		"  _ = CorrectionPlan",
		"  _ = NewInvocation([]byte(\"LSH_REVIEW_CONTEXT\"))",
		"  prompt := invocation.Prompt()",
		"  if len(prompt) > 0 { return nil, nil }",
		"  for retry := 0; retry < 1; retry++ {}",
		"  return nil, nil",
		"}",
	}, "\n") + "\n"

	violations := sourceViolations("bad_adapter.go", []byte(source))
	present := map[string]bool{}
	for _, v := range violations {
		present[v] = true
	}
	for _, want := range []string{
		"imports provider-owned review semantics",
		"uses provider-owned identifier ReviewerResultSchema",
		"uses provider-owned identifier AdmitArtifact",
		"uses provider-owned identifier CaptureAdmittedReviewerResult",
		"uses provider-owned identifier CorrectionPlan",
		"uses provider-owned identifier NewInvocation",
		"contains provider prompt text",
		"declares reviewer binding field subject_hash",
		"measures adapter bytes",
		"contains a loop",
	} {
		if !present[want] {
			t.Fatalf("violations = %v, missing %q", violations, want)
		}
	}
}

func TestReviewerAdapterGuardRequiresExplicitClassification(t *testing.T) {
	sources := map[string][]byte{
		"claude_adapter.go": []byte("package reviewerprovider\ntype ClaudeAdapter struct{}\nfunc (adapter *ClaudeAdapter) Review() {}\n"),
		"future.go":         []byte("package reviewerprovider\nfunc (adapter *FutureAdapter) Review() {}\n"),
	}
	violations := inventoryViolations(sources)
	for _, v := range violations {
		if v == "unclassified adapter implementation future.go" {
			return
		}
	}
	t.Fatalf("inventory violations = %v, want unclassified adapter", violations)
}
