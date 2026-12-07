package reviewtransaction

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"
)

// gateEvaluationFiles is the closed list of files a review validate call
// reaches. Absent files are skipped, so a file that returns under one of these
// names is scanned again.
var gateEvaluationFiles = []string{
	"gate.go",
	"compact_gate.go",
	"compact_gate_discovery_baseline.go",
	"legacy_projection.go",
	"native_request.go",
	"compact_approved_invalidation.go",
}

var gateForbiddenCallees = map[string]bool{
	"acquireStoreLock": true,
	"writeAtomic":      true,
	"os.Remove":        true,
}

// gateCalleeName names a call as `fn` or `pkg.fn`; any other shape is "".
func gateCalleeName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		if x, ok := fn.X.(*ast.Ident); ok {
			return x.Name + "." + fn.Sel.Name
		}
	}
	return ""
}

func scanGateFile(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var violations []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if name := gateCalleeName(call); gateForbiddenCallees[name] {
			violations = append(violations, fmt.Sprintf("%s: %s", fset.Position(call.Pos()), name))
		}
		return true
	})
	return violations, nil
}

func TestNoGateWritesAuthority_CallAbsenceGuard(t *testing.T) {
	var violations []string
	for _, name := range gateEvaluationFiles {
		found, err := scanGateFile(name)
		if err != nil {
			t.Fatalf("scan %s: %v", name, err)
		}
		violations = append(violations, found...)
	}
	if len(violations) > 0 {
		t.Fatalf("gate evaluation code calls a write primitive (must be zero after Slice 7's deletion): %v", violations)
	}
}
