package reviewtransaction

import "testing"

// The promoted candidate resolver files never mutate review state. The list is
// closed on purpose: other candidate_*.go files in this package are unrelated.
func TestCandidateReadOnlyGuardHoldsForPromotedFiles(t *testing.T) {
	for _, file := range []string{"candidate_relation.go", "candidate_identity.go"} {
		t.Run(file, func(t *testing.T) {
			violations, err := scanShadowReadOnlySourceFile(file)
			if err != nil {
				t.Fatalf("scanShadowReadOnlySourceFile(%s): %v", file, err)
			}
			if len(violations) > 0 {
				t.Fatalf("%s references mutation shapes: %v", file, violations)
			}
		})
	}
}
