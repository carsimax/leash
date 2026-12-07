package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// adapterForbiddenToken is one text fragment that would show an adapter
// building the review subprocess protocol by itself.
type adapterForbiddenToken struct {
	category string
	token    string
}

// adapterForbiddenTokens is ordered: the order fixes the order of reported
// violations.
var adapterForbiddenTokens = []adapterForbiddenToken{
	{"CLI flag literal", "--result-artifact"},
	{"CLI flag literal", "--expected-revision"},
	{"CLI flag literal", "--consent"},
	{"CLI flag literal", "--repository-context"},
	{"CLI flag literal", "--captured-results"},
	{"revision identity", "ExpectedRevision"},
	{"revision identity", "expected_revision"},
	{"revision identity", "expected-revision"},
	{"target/lineage identity", "LineageID"},
	{"target/lineage identity", "lineage_id"},
	{"target/lineage identity", "TargetIdentity"},
	{"target/lineage identity", "target_identity"},
	{"binding JSON", "ReviewBinding"},
	{"binding JSON", "binding.json"},
	{"binding JSON", "lsh.sdd-review-binding"},
}

// adapterScanDirs lists the adapter packages to scan. A missing directory
// yields an empty glob, so a future adapter is covered once it appears.
var adapterScanDirs = []string{"pi", "claude"}

// scanAdapterForbiddenConstructions reports one entry per forbidden token found
// anywhere in src, comments and strings included.
func scanAdapterForbiddenConstructions(filename string, src []byte) []string {
	text := string(src)
	var violations []string
	for _, ft := range adapterForbiddenTokens {
		if strings.Contains(text, ft.token) {
			violations = append(violations, fmt.Sprintf("%s: forbidden construction (%s) %s", filename, ft.category, ft.token))
		}
	}
	return violations
}

func scanAdapterForbiddenConstructionsFile(path string) ([]string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return scanAdapterForbiddenConstructions(path, src), nil
}

func productionAdapterFiles() ([]string, error) {
	var files []string
	for _, dir := range adapterScanDirs {
		matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			if strings.HasSuffix(m, "_test.go") {
				continue
			}
			files = append(files, m)
		}
	}
	sort.Strings(files)
	return files, nil
}

func TestAdapterForbiddenConstructionGuardCatchesKnownShapes(t *testing.T) {
	cases := []struct {
		name          string
		src           string
		wantViolation bool
	}{
		{
			name:          "clean adapter source",
			src:           "package opencode\n\nfunc (a *Adapter) Detect() (bool, error) { return true, nil }\n",
			wantViolation: false,
		},
		{
			name:          "constructs a review CLI flag literal",
			src:           "package opencode\n\nfunc dispatch() []string { return []string{\"review\", \"--expected-revision\", \"abc\"} }\n",
			wantViolation: true,
		},
		{
			name:          "declares a lineage identity field",
			src:           "package pi\n\ntype dispatchRequest struct {\n\tLineageID string\n}\n",
			wantViolation: true,
		},
		{
			name:          "declares a ReviewBinding shape",
			src:           "package claude\n\ntype ReviewBinding struct {\n\tLineage string\n}\n",
			wantViolation: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			violations := scanAdapterForbiddenConstructions("synthetic_adapter_test_input.go", []byte(tc.src))
			if (len(violations) > 0) != tc.wantViolation {
				t.Fatalf("violations = %v (len=%d), want non-empty=%v", violations, len(violations), tc.wantViolation)
			}
		})
	}
}

func TestAdapterForbiddenConstructionGuardHoldsForProductionFiles(t *testing.T) {
	files, err := productionAdapterFiles()
	if err != nil {
		t.Fatalf("productionAdapterFiles: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no production adapter .go files found — guard has nothing to prove")
	}
	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			violations, err := scanAdapterForbiddenConstructionsFile(file)
			if err != nil {
				t.Fatalf("scanAdapterForbiddenConstructionsFile(%s): %v", file, err)
			}
			if len(violations) > 0 {
				t.Fatalf("%s references forbidden constructions: %v", file, violations)
			}
		})
	}
}
