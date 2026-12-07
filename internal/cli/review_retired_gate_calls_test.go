package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Gate-authorization functions that were deleted stay deleted: no production
// call in internal/cli or internal/reviewtransaction names them.

// retiredGateCall is one production call whose callee has a forbidden name.
type retiredGateCall struct {
	position string
	name     string
}

// retiredGateCalleeName returns the plain identifier or the selector name of
// a call's function. Index, paren and literal shapes have no name. There is no
// type resolution, so a method or value receiver counts as well.
func retiredGateCalleeName(call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		return fun.Sel.Name
	}
	return ""
}

func retiredGateScanRoots(t *testing.T) []string {
	t.Helper()
	var roots []string
	for _, dir := range []string{".", "../reviewtransaction"} {
		root, err := filepath.Abs(dir)
		if err != nil {
			t.Fatalf("resolve %s: %v", dir, err)
		}
		roots = append(roots, root)
	}
	return roots
}

func findRetiredGateCalls(t *testing.T, forbidden map[string]bool) []retiredGateCall {
	t.Helper()
	var calls []retiredGateCall
	for _, root := range retiredGateScanRoots(t) {
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatalf("read %s: %v", root, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(root, name)
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				if callee := retiredGateCalleeName(call); forbidden[callee] {
					calls = append(calls, retiredGateCall{position: fset.Position(call.Pos()).String(), name: callee})
				}
				return true
			})
		}
	}
	return calls
}

func prePRCompositionCallPositions(t *testing.T) []string {
	t.Helper()
	var violations []string
	for _, call := range findRetiredGateCalls(t, map[string]bool{"EvaluateCompactPrePRChain": true}) {
		violations = append(violations, call.position)
	}
	return violations
}

func TestPrePRComposition_ZeroCallers(t *testing.T) {
	if violations := prePRCompositionCallPositions(t); len(violations) > 0 {
		t.Fatalf("EvaluateCompactPrePRChain is still called from production code (must be zero after Slice 5's deletion): %v", violations)
	}
}

// TestPrePRGate_KillSwitchBeforeComposition_TriviallyPreserved repeats the
// zero-caller scan on purpose: it is the named regression pin for #2239.
func TestPrePRGate_KillSwitchBeforeComposition_TriviallyPreserved(t *testing.T) {
	if violations := prePRCompositionCallPositions(t); len(violations) > 0 {
		t.Fatalf("#2239 requires composition never to run at all (not merely after the kill switch): %v", violations)
	}
}

func TestCandidateDecline_ZeroCallers(t *testing.T) {
	forbidden := map[string]bool{
		"ResolveCandidateDeclineForGate": true,
		"RecordCandidateDecline":         true,
	}
	var violations []string
	for _, call := range findRetiredGateCalls(t, forbidden) {
		violations = append(violations, call.position+": "+call.name)
	}
	if len(violations) > 0 {
		t.Fatalf("candidate decline gate authorization is still constructed from production code (must be zero after Slice 6's deletion): %v", violations)
	}
}
