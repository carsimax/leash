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
	"strconv"
	"strings"
	"testing"
)

// The refusal ratchet analyzer. It walks the production source of a package
// and sorts every operator-visible refusal into one of: names a runnable
// `lsh ...` continuation, carries a valid by-design marker, is exempt
// propagation (a %w wrap), cannot be judged (runtime-built text), or is a
// violation that the baseline file has to freeze.

const (
	refusalMarkerHint             = "refusal:by-design"
	refusalErrorMethodConstructor = "Error() string"
	refusalResolveDepthLimit      = 6
	// refusalRatchetFieldCarriedCeiling bounds the struct-field refusals that
	// name no exit. It only ever goes down.
	refusalRatchetFieldCarriedCeiling = 70
	refusalRatchetUpdateEnv           = "LSH_REFUSAL_RATCHET_UPDATE"
	refusalRatchetTestName            = "TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign"
)

// refusalByDesignShapes is the closed vocabulary of by-design shapes; it must
// stay equal to the ByDesign* constants of bench/classify.go.
var refusalByDesignShapes = map[string]bool{
	"operator-knowledge": true,
	"world-action":       true,
	"human-authority":    true,
}

// refusalFieldCarrierKeys is the closed allowlist of struct-field keys whose
// string value explains a refusal. Lowercase "reason" is left out on purpose.
var refusalFieldCarrierKeys = map[string]bool{
	"Reason":  true,
	"Message": true,
	"message": true,
}

var (
	refusalMarkerGrammar     = regexp.MustCompile(`^refusal:by-design\s+([a-z-]+):\s*(\S.*)$`)
	refusalNamedContinuation = regexp.MustCompile(`lsh [a-z][a-z-]*`)
)

// refusalSite is one place where a refusal message originates.
type refusalSite struct {
	file        string
	line        int
	constructor string
	message     string
}

// refusalBaselineKey identifies a site in the baseline file. The line number is
// left out so that unrelated edits do not churn the baseline.
func refusalBaselineKey(file, message string) string {
	return file + "\t" + strconv.Quote(message)
}

func (site refusalSite) key() string { return refusalBaselineKey(site.file, site.message) }

// refusalAnalysis accumulates what the analyzer found.
type refusalAnalysis struct {
	violations         []refusalSite
	satisfiedNamed     int
	satisfiedAnnotated int
	exemptWraps        int
	unanalyzable       []refusalSite
	analyzed           map[string]bool
	fieldViolations    []refusalSite
	fieldSatisfied     int
	fieldCarried       map[string]bool
	problems           []string
}

func newRefusalAnalysis() refusalAnalysis {
	return refusalAnalysis{analyzed: map[string]bool{}, fieldCarried: map[string]bool{}}
}

func (a *refusalAnalysis) merge(other refusalAnalysis) {
	a.violations = append(a.violations, other.violations...)
	a.satisfiedNamed += other.satisfiedNamed
	a.satisfiedAnnotated += other.satisfiedAnnotated
	a.exemptWraps += other.exemptWraps
	a.unanalyzable = append(a.unanalyzable, other.unanalyzable...)
	if a.analyzed == nil {
		a.analyzed = map[string]bool{}
	}
	for key := range other.analyzed {
		a.analyzed[key] = true
	}
	a.fieldViolations = append(a.fieldViolations, other.fieldViolations...)
	a.fieldSatisfied += other.fieldSatisfied
	if a.fieldCarried == nil {
		a.fieldCarried = map[string]bool{}
	}
	for key := range other.fieldCarried {
		a.fieldCarried[key] = true
	}
	a.problems = append(a.problems, other.problems...)
}

// refusalSourceFile is one labelled file of a package to analyze.
type refusalSourceFile struct {
	label  string
	source []byte
}

// analyzeRefusalPackage analyzes a whole package at once, because a message can
// be composed from a helper or constant declared in a sibling file.
func analyzeRefusalPackage(files []refusalSourceFile) (refusalAnalysis, error) {
	fset := token.NewFileSet()
	parsed := make([]*ast.File, 0, len(files))
	for _, file := range files {
		node, err := parser.ParseFile(fset, file.label, file.source, parser.ParseComments)
		if err != nil {
			return refusalAnalysis{}, err
		}
		parsed = append(parsed, node)
	}
	resolver := newRefusalTextResolver(parsed)
	result := newRefusalAnalysis()
	for i, node := range parsed {
		result.merge(analyzeRefusalFile(fset, files[i].label, node, resolver))
	}
	sort.Strings(result.problems)
	return result, nil
}

// analyzeRefusalSource treats one source as a one-file package.
func analyzeRefusalSource(label string, source []byte) (refusalAnalysis, error) {
	return analyzeRefusalPackage([]refusalSourceFile{{label: label, source: source}})
}

// refusalMarker is one comment that mentions the by-design hint.
type refusalMarker struct {
	shape     string
	reason    string
	malformed string
	consumed  bool
}

func normalizeRefusalComment(text string) string {
	text = strings.TrimPrefix(text, "//")
	text = strings.TrimPrefix(text, "/*")
	text = strings.TrimSpace(text)
	text = strings.TrimSuffix(text, "*/")
	return strings.TrimSpace(text)
}

func collectRefusalMarkers(fset *token.FileSet, label string, file *ast.File) map[int]*refusalMarker {
	markers := map[int]*refusalMarker{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			text := normalizeRefusalComment(comment.Text)
			if !strings.Contains(text, refusalMarkerHint) {
				continue
			}
			line := fset.Position(comment.End()).Line
			marker := &refusalMarker{}
			if match := refusalMarkerGrammar.FindStringSubmatch(text); match != nil {
				marker.shape = match[1]
				marker.reason = strings.TrimSpace(match[2])
			} else {
				marker.malformed = fmt.Sprintf("%s:%d has a malformed refusal:by-design marker (%q); the grammar is `refusal:by-design <shape>: <reason>`", label, line, text)
			}
			markers[line] = marker
		}
	}
	return markers
}

// refusalFileWalk carries the per-file state of one analysis.
type refusalFileWalk struct {
	fset     *token.FileSet
	label    string
	markers  map[int]*refusalMarker
	resolver *refusalTextResolver
	result   refusalAnalysis
}

// take returns the marker on the site line or the line directly above it, and
// marks it consumed. A marker can serve more than one site.
func (w *refusalFileWalk) take(line int) *refusalMarker {
	marker := w.markers[line]
	if marker == nil {
		marker = w.markers[line-1]
	}
	if marker != nil {
		marker.consumed = true
	}
	return marker
}

func (w *refusalFileWalk) problem(format string, args ...any) {
	w.result.problems = append(w.result.problems, fmt.Sprintf(format, args...))
}

func analyzeRefusalFile(fset *token.FileSet, label string, file *ast.File, resolver *refusalTextResolver) refusalAnalysis {
	w := &refusalFileWalk{
		fset:     fset,
		label:    label,
		markers:  collectRefusalMarkers(fset, label, file),
		resolver: resolver,
		result:   newRefusalAnalysis(),
	}
	w.walkConstructorCalls(file)
	w.walkErrorMethods(file)
	w.walkFieldCarriers(file)
	w.reportOrphanMarkers()
	sort.Strings(w.result.problems)
	return w.result
}

// refusalConstructorName names errors.New and fmt.Errorf calls; every other
// call (aliased imports included) yields "".
func refusalConstructorName(call *ast.CallExpr) string {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	receiver, ok := selector.X.(*ast.Ident)
	if !ok {
		return ""
	}
	switch {
	case receiver.Name == "errors" && selector.Sel.Name == "New":
		return "errors.New"
	case receiver.Name == "fmt" && selector.Sel.Name == "Errorf":
		return "fmt.Errorf"
	}
	return ""
}

// refusalStaticMessage returns the text of a message built only from string
// literals, parentheses and + concatenation.
func refusalStaticMessage(expr ast.Expr) (string, bool) {
	switch node := expr.(type) {
	case *ast.BasicLit:
		if node.Kind != token.STRING {
			return "", false
		}
		value, err := strconv.Unquote(node.Value)
		if err != nil {
			return "", false
		}
		return value, true
	case *ast.ParenExpr:
		return refusalStaticMessage(node.X)
	case *ast.BinaryExpr:
		if node.Op != token.ADD {
			return "", false
		}
		left, ok := refusalStaticMessage(node.X)
		if !ok {
			return "", false
		}
		right, ok := refusalStaticMessage(node.Y)
		if !ok {
			return "", false
		}
		return left + right, true
	}
	return "", false
}

func (w *refusalFileWalk) runtimeBuilt(site refusalSite, marker *refusalMarker) {
	// A malformed marker taken by a runtime-built site is consumed and reported
	// nowhere; only a well-formed one is called out.
	if marker != nil && marker.malformed == "" {
		w.problem("%s:%d carries a refusal:by-design marker on a runtime-built message; the marker exempts nothing it cannot see", site.file, site.line)
	}
	w.result.unanalyzable = append(w.result.unanalyzable, site)
}

func (w *refusalFileWalk) walkConstructorCalls(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		constructor := refusalConstructorName(call)
		if constructor == "" || len(call.Args) == 0 {
			return true
		}
		site := refusalSite{file: w.label, line: w.fset.Position(call.Pos()).Line, constructor: constructor}
		marker := w.take(site.line)
		message, static := refusalStaticMessage(call.Args[0])
		if !static {
			w.runtimeBuilt(site, marker)
			return true
		}
		site.message = message
		w.result.analyzed[site.key()] = true
		if constructor == "fmt.Errorf" && strings.Contains(message, "%w") {
			if marker != nil {
				if marker.malformed != "" {
					w.result.problems = append(w.result.problems, marker.malformed)
				} else {
					w.problem("%s:%d carries a refusal:by-design marker on a propagation site (%%w wrap); wraps are exempt plumbing and the marker exempts nothing", site.file, site.line)
				}
			}
			w.result.exemptWraps++
			return true
		}
		var rendered []string
		for _, arg := range call.Args {
			if text := w.resolver.render(arg); text != "" {
				rendered = append(rendered, text)
			}
		}
		w.classify(site, marker, message, strings.Join(rendered, "\n"))
		return true
	})
}

func refusalIsErrorMethod(decl *ast.FuncDecl) bool {
	if decl.Recv == nil || decl.Body == nil || decl.Name.Name != "Error" {
		return false
	}
	if decl.Type.Params != nil && len(decl.Type.Params.List) != 0 {
		return false
	}
	return refusalReturnsOneString(decl.Type)
}

func refusalReturnsOneString(fn *ast.FuncType) bool {
	if fn.Results == nil || len(fn.Results.List) != 1 {
		return false
	}
	ident, ok := fn.Results.List[0].Type.(*ast.Ident)
	return ok && ident.Name == "string"
}

func (w *refusalFileWalk) walkErrorMethods(file *ast.File) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !refusalIsErrorMethod(fn) {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			ret, ok := node.(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return true
			}
			result := ret.Results[0]
			if call, ok := result.(*ast.CallExpr); ok && refusalConstructorName(call) != "" {
				return true
			}
			site := refusalSite{file: w.label, line: w.fset.Position(ret.Pos()).Line, constructor: refusalErrorMethodConstructor}
			marker := w.take(site.line)
			message, static := refusalStaticMessage(result)
			if !static {
				w.runtimeBuilt(site, marker)
				return true
			}
			site.message = message
			w.result.analyzed[site.key()] = true
			w.classify(site, marker, message, w.resolver.render(result))
			return true
		})
	}
}

// refusalFieldText renders the compile-time text of a field value; calls and
// any other shape render nothing.
func (w *refusalFileWalk) refusalFieldText(expr ast.Expr) string {
	switch node := expr.(type) {
	case *ast.BasicLit, *ast.Ident:
		return w.resolver.render(node)
	case *ast.ParenExpr:
		return w.refusalFieldText(node.X)
	case *ast.BinaryExpr:
		if node.Op != token.ADD {
			return ""
		}
		return w.refusalFieldText(node.X) + w.refusalFieldText(node.Y)
	}
	return ""
}

func (w *refusalFileWalk) walkFieldCarriers(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		kv, ok := node.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || !refusalFieldCarrierKeys[key.Name] {
			return true
		}
		operatorText := w.refusalFieldText(kv.Value)
		if operatorText == "" {
			return true
		}
		message, static := refusalStaticMessage(kv.Value)
		if !static {
			message = operatorText
		}
		site := refusalSite{file: w.label, line: w.fset.Position(kv.Pos()).Line, constructor: key.Name + ": string", message: message}
		w.result.fieldCarried[site.key()] = true
		// Any marker satisfies a field carrier, whatever its shape or form, and
		// raises no problem here.
		if marker := w.take(site.line); marker != nil || refusalNamedContinuation.MatchString(operatorText) {
			w.result.fieldSatisfied++
			return true
		}
		w.result.fieldViolations = append(w.result.fieldViolations, site)
		return true
	})
}

// classify judges a carrier 1 or 2 site that has a static message.
func (w *refusalFileWalk) classify(site refusalSite, marker *refusalMarker, authored, operatorText string) {
	namedAtSite := refusalNamedContinuation.MatchString(authored)
	namedToOperator := namedAtSite || refusalNamedContinuation.MatchString(operatorText)
	switch {
	case marker != nil && marker.malformed != "":
		w.result.problems = append(w.result.problems, marker.malformed)
	case marker != nil && !refusalByDesignShapes[marker.shape]:
		w.problem("%s:%d declares by-design shape %q, which is not in the closed vocabulary (operator-knowledge, world-action, human-authority); an unrecognized shape is a corpus error, never a pass", site.file, site.line, marker.shape)
	case marker != nil && namedAtSite:
		w.problem("%s:%d is contradictory: the message names a `lsh` continuation AND the site declares by-design %q; a refusal either has a runnable exit or it does not -- the two claims are mutually exclusive", site.file, site.line, marker.shape)
	case marker != nil:
		w.result.satisfiedAnnotated++
	case namedToOperator:
		w.result.satisfiedNamed++
	default:
		w.result.violations = append(w.result.violations, site)
	}
}

func (w *refusalFileWalk) reportOrphanMarkers() {
	lines := make([]int, 0, len(w.markers))
	for line := range w.markers {
		lines = append(lines, line)
	}
	sort.Ints(lines)
	for _, line := range lines {
		marker := w.markers[line]
		if marker.consumed {
			continue
		}
		if marker.malformed != "" {
			w.result.problems = append(w.result.problems, marker.malformed)
			continue
		}
		w.problem("%s:%d has a refusal:by-design marker adjacent to no refusal-origin site; a marker attached to nothing exempts nothing", w.label, line)
	}
}

// refusalTextResolver renders the compile-time-visible text of an expression,
// following package constants, variables and string helpers.
type refusalTextResolver struct {
	values    map[string]ast.Expr
	functions map[string]*ast.FuncDecl
}

func newRefusalTextResolver(files []*ast.File) *refusalTextResolver {
	resolver := &refusalTextResolver{values: map[string]ast.Expr{}, functions: map[string]*ast.FuncDecl{}}
	for _, file := range files {
		for _, decl := range file.Decls {
			switch node := decl.(type) {
			case *ast.GenDecl:
				if node.Tok != token.CONST && node.Tok != token.VAR {
					continue
				}
				for _, spec := range node.Specs {
					value, ok := spec.(*ast.ValueSpec)
					if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
						continue
					}
					resolver.values[value.Names[0].Name] = value.Values[0]
				}
			case *ast.FuncDecl:
				if node.Recv != nil || node.Body == nil || !refusalReturnsOneString(node.Type) {
					continue
				}
				resolver.functions[node.Name.Name] = node
			}
		}
	}
	return resolver
}

// render renders an expression from depth 0 with a fresh cycle guard.
func (r *refusalTextResolver) render(expr ast.Expr) string {
	return r.text(expr, 0, map[string]bool{})
}

func (r *refusalTextResolver) text(expr ast.Expr, depth int, visiting map[string]bool) string {
	if expr == nil || depth > refusalResolveDepthLimit {
		return ""
	}
	switch node := expr.(type) {
	case *ast.BasicLit:
		if node.Kind != token.STRING {
			return ""
		}
		value, err := strconv.Unquote(node.Value)
		if err != nil {
			return ""
		}
		return value
	case *ast.ParenExpr:
		return r.text(node.X, depth, visiting)
	case *ast.BinaryExpr:
		if node.Op != token.ADD {
			return ""
		}
		return r.text(node.X, depth, visiting) + r.text(node.Y, depth, visiting)
	case *ast.Ident:
		value, ok := r.values[node.Name]
		if !ok || visiting[node.Name] {
			return ""
		}
		visiting[node.Name] = true
		defer delete(visiting, node.Name)
		return r.text(value, depth+1, visiting)
	case *ast.CallExpr:
		switch callee := node.Fun.(type) {
		case *ast.Ident:
			fn, ok := r.functions[callee.Name]
			if !ok || visiting[callee.Name] {
				return ""
			}
			visiting[callee.Name] = true
			defer delete(visiting, callee.Name)
			return r.renderFunction(fn, depth+1, visiting)
		case *ast.SelectorExpr:
			pkg, ok := callee.X.(*ast.Ident)
			if !ok || (pkg.Name != "fmt" && pkg.Name != "strings") {
				return ""
			}
			var parts []string
			for _, arg := range node.Args {
				if text := r.text(arg, depth+1, visiting); text != "" {
					parts = append(parts, text)
				}
			}
			return strings.Join(parts, "\n")
		}
	}
	return ""
}

func (r *refusalTextResolver) renderFunction(fn *ast.FuncDecl, depth int, visiting map[string]bool) string {
	var parts []string
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		ret, ok := node.(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			return true
		}
		if text := r.text(ret.Results[0], depth, visiting); text != "" {
			parts = append(parts, text)
		}
		return true
	})
	return strings.Join(parts, "\n")
}

// refusalProductionPackages lists the production directories the ratchet
// governs, relative to internal/cli, with their repository label prefixes.
var refusalProductionPackages = []struct {
	dir    string
	prefix string
}{
	{dir: ".", prefix: "internal/cli"},
	{dir: filepath.Join("..", "reviewtransaction"), prefix: "internal/reviewtransaction"},
}

func analyzeProductionRefusals(t *testing.T) refusalAnalysis {
	t.Helper()
	total := newRefusalAnalysis()
	for _, pkg := range refusalProductionPackages {
		entries, err := os.ReadDir(pkg.dir)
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
		files := make([]refusalSourceFile, 0, len(names))
		for _, name := range names {
			source, err := os.ReadFile(filepath.Join(pkg.dir, name))
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, refusalSourceFile{label: path.Join(pkg.prefix, name), source: source})
		}
		analysis, err := analyzeRefusalPackage(files)
		if err != nil {
			t.Fatalf("parse %s: %v", pkg.prefix, err)
		}
		total.merge(analysis)
	}
	return total
}

// analyzeSyntheticRefusals runs the analyzer over one synthetic source file.
func analyzeSyntheticRefusals(t *testing.T, source string) refusalAnalysis {
	t.Helper()
	analysis, err := analyzeRefusalSource("synthetic/synthetic.go", []byte(source))
	if err != nil {
		t.Fatalf("parse synthetic source: %v", err)
	}
	return analysis
}

// refusalBaselinePath is the baseline file at the repository root.
var refusalBaselinePath = filepath.Join("..", "..", ".refusal-ratchet-baseline.txt")

// readRefusalBaseline returns the raw baseline lines (empties included) and the
// set of non-empty entries.
func readRefusalBaseline() ([]string, map[string]bool, error) {
	data, err := os.ReadFile(refusalBaselinePath)
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	entries := map[string]bool{}
	for _, line := range lines {
		if line != "" {
			entries[line] = true
		}
	}
	return lines, entries, nil
}

// writeRefusalBaseline writes the sorted, de-duplicated violation keys.
func writeRefusalBaseline(current map[string]refusalSite) error {
	keys := make([]string, 0, len(current))
	for key := range current {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return os.WriteFile(refusalBaselinePath, []byte(strings.Join(keys, "\n")+"\n"), 0o644)
}

// classifyRefusalBaselineDrift splits the baseline entries that are no longer
// current violations into absent (match no analyzed site) and resolved (the
// site is still analyzed but no longer violates).
func classifyRefusalBaselineDrift(lines []string, analyzed map[string]bool, current map[string]refusalSite) (absent, resolved []string) {
	for _, line := range lines {
		if line == "" {
			continue
		}
		if _, still := current[line]; still {
			continue
		}
		if analyzed[line] {
			resolved = append(resolved, line)
		} else {
			absent = append(absent, line)
		}
	}
	sort.Strings(absent)
	sort.Strings(resolved)
	return absent, resolved
}

// reportFieldCarriedRefusals logs every struct-field refusal that names no
// exit and fails when their number grows past the ceiling.
func reportFieldCarriedRefusals(t *testing.T, analysis refusalAnalysis) {
	t.Helper()
	violations := append([]refusalSite(nil), analysis.fieldViolations...)
	sort.SliceStable(violations, func(i, j int) bool {
		if violations[i].file != violations[j].file {
			return violations[i].file < violations[j].file
		}
		return violations[i].line < violations[j].line
	})
	t.Logf("field-carried refusals (#2416): %d name no exit, %d satisfied; ceiling %d", len(violations), analysis.fieldSatisfied, refusalRatchetFieldCarriedCeiling)
	for _, site := range violations {
		t.Logf("field-carried refusal names no exit: %s:%d %s = %q", site.file, site.line, site.constructor, site.message)
	}
	if count := len(violations); count > refusalRatchetFieldCarriedCeiling {
		t.Errorf("field-carried refusals with no named exit grew from %d to %d.\n"+
			"  Every offender is listed above. Name the runnable continuation in the new one\n"+
			"  (`lsh ...`), or annotate it:\n"+
			"    // refusal:by-design <operator-knowledge|world-action|human-authority>: <why>\n"+
			"  Raising refusalRatchetFieldCarriedCeiling is not one of the exits.",
			refusalRatchetFieldCarriedCeiling, count)
	}
}
