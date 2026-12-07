package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"
)

// The native review CLI entrypoints never reach the review offer or the
// review core directly: review stays an explicit user choice.

var reviewOfferEntrypointFiles = []string{
	"review.go",
	"review_assess.go",
	"review_facade.go",
	"review_mode.go",
}

var reviewOfferForbiddenSelectors = map[string]bool{
	"OfferReviewAfterVerify": true,
	"ReviewCore":             true,
}

// reviewOfferSelectorViolations reports every reviewtransaction.<Name>
// selector with a forbidden name, whether it is a call or a type reference.
// Aliased imports are not recognized.
func reviewOfferSelectorViolations(fset *token.FileSet, file *ast.File) []string {
	var violations []string
	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := selector.X.(*ast.Ident)
		if !ok || pkg.Name != "reviewtransaction" || !reviewOfferForbiddenSelectors[selector.Sel.Name] {
			return true
		}
		violations = append(violations, fmt.Sprintf("%s: references reviewtransaction.%s", fset.Position(selector.Pos()).String(), selector.Sel.Name))
		return true
	})
	return violations
}

func scanReviewOfferAbsenceCLISource(filename, src string) []string {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return []string{err.Error()}
	}
	return reviewOfferSelectorViolations(fset, file)
}

func scanReviewOfferAbsenceCLIFile(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	return reviewOfferSelectorViolations(fset, file), nil
}

func TestReviewOfferAbsenceGuardCatchesKnownShapesCLI(t *testing.T) {
	cases := []struct {
		name          string
		source        string
		wantViolation bool
	}{
		{
			name: "clean source",
			source: `package cli

func example() int { return 1 }
`,
			wantViolation: false,
		},
		{
			name: "calls OfferReviewAfterVerify directly",
			source: `package cli

import (
	"context"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func example(ctx context.Context) {
	reviewtransaction.OfferReviewAfterVerify(ctx, "", reviewtransaction.OfferRequest{})
}
`,
			wantViolation: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			violations := scanReviewOfferAbsenceCLISource("synthetic_offer_absence_cli_test_input.go", tc.source)
			if (len(violations) > 0) != tc.wantViolation {
				t.Fatalf("violations = %v (len=%d), want non-empty=%v", violations, len(violations), tc.wantViolation)
			}
		})
	}
}

func TestReviewOfferAbsenceGuardHoldsForScopedCLIFiles(t *testing.T) {
	if len(reviewOfferEntrypointFiles) == 0 {
		t.Fatal("native review CLI entrypoint inventory must not be empty")
	}
	for _, file := range reviewOfferEntrypointFiles {
		t.Run(file, func(t *testing.T) {
			if _, err := os.Stat(file); err != nil {
				t.Fatalf("inventoried native review CLI entrypoint %q must exist: %v", file, err)
			}
			violations, err := scanReviewOfferAbsenceCLIFile(file)
			if err != nil {
				t.Fatalf("scanReviewOfferAbsenceCLIFile(%s): %v", file, err)
			}
			if len(violations) > 0 {
				t.Fatalf("%s references offer/ReviewCore symbols outside the door: %v", file, violations)
			}
		})
	}
}
