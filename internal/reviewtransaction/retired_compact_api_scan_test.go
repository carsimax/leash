package reviewtransaction

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// retiredCompactAPIDirs lists the production packages that must not bring
// back the compact-v2 receipt and gate API. A missing directory is an empty
// glob, which is fine.
var retiredCompactAPIDirs = []string{".", "../cli", "../sddstatus"}

var retiredCompactAPINames = map[string]bool{
	"AssessCompactGateTarget":        true,
	"CompactGateTargetApplicability": true,
	"CompactGateTargetAssessment":    true,
	"CompactReceipt":                 true,
	"CompactReceiptEqual":            true,
	"CompactReceiptSchema":           true,
	"CompactReceiptSchemaOf":         true,
	"EvaluateCompactGate":            true,
	"ParseCompactReceipt":            true,
	"SDDReceiptRef":                  true,
	"ValidateSDDReceiptRef":          true,
	"WriteCompactReceiptAtomic":      true,
}

// retiredAPIViolations reports every identifier in path that names a retired
// API; strings and comments are not inspected.
func retiredAPIViolations(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	violations := []string{}
	ast.Inspect(file, func(node ast.Node) bool {
		ident, ok := node.(*ast.Ident)
		if ok && retiredCompactAPINames[ident.Name] {
			violations = append(violations, fmt.Sprintf("%s: %s", fset.Position(ident.Pos()), ident.Name))
		}
		return true
	})
	return violations, nil
}

func TestCompactReceiptAndGateAPIsAreAbsentFromProductionPackages(t *testing.T) {
	for _, dir := range retiredCompactAPIDirs {
		matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		var files []string
		for _, m := range matches {
			if !strings.HasSuffix(m, "_test.go") {
				files = append(files, m)
			}
		}
		sort.Strings(files)
		for _, path := range files {
			violations, err := retiredAPIViolations(path)
			if err != nil {
				t.Fatalf("scan %s: %v", path, err)
			}
			if len(violations) > 0 {
				t.Errorf("%s retains retired compact-v2 receipt/gate APIs: %v", path, violations)
			}
		}
	}
}
