package cli

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// SDD and OpenSpec were retired in v4.0.0. They must not resurface as current
// features in CLI output or in the string literals of the CLI and TUI code.
var retiredWorkflowText = regexp.MustCompile(`(?i)sdd|openspec`)

func TestCLIHelpShowsNoRetiredWorkflowText(t *testing.T) {
	var storeReset bytes.Buffer
	if err := RunReviewStoreReset([]string{"--help"}, &storeReset); err != nil {
		t.Fatalf("%s: %v", "review store-reset --help", err)
	}
	outputs := []struct {
		name   string
		output string
	}{
		{name: "dry-run", output: RenderDryRun(InstallResult{Selection: model.Selection{SDDMode: model.SDDModeMulti}})},
		{name: "review store-reset --help", output: storeReset.String()},
	}
	for _, out := range outputs {
		if match := retiredWorkflowText.FindString(out.output); match != "" {
			t.Errorf("%s shows retired workflow text %q:\n%s", out.name, match, out.output)
		}
	}
}

// retiredWorkflowLiteralAllowlist names the literals that still match, keyed by
// file and then by exact value, each with its reason. It may only shrink.
var retiredWorkflowLiteralAllowlist = map[string]map[string]string{
	"internal/cli/validate.go": {
		"unsupported sdd-mode %q (valid: single, multi)": "unreachable validation of an install flag field nothing assigns",
	},
}

func TestSourceStringsHaveNoRetiredWorkflowText(t *testing.T) {
	seen := map[string]map[string]bool{}
	scanned := 0
	for _, root := range []string{".", "../tui"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if root == "." && path != root {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			scanned++
			key := filepath.ToSlash(filepath.Join("internal", "cli", path))
			ast.Inspect(file, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil || !retiredWorkflowText.MatchString(value) {
					return true
				}
				if _, allowed := retiredWorkflowLiteralAllowlist[key][value]; allowed {
					if seen[key] == nil {
						seen[key] = map[string]bool{}
					}
					seen[key][value] = true
					return true
				}
				t.Errorf("%s: string literal names a retired workflow: %q", key, value)
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned == 0 {
		t.Fatal("no source files scanned")
	}
	for file, literals := range retiredWorkflowLiteralAllowlist {
		for literal := range literals {
			if !seen[file][literal] {
				t.Errorf("%s: allowlisted literal %q no longer appears; remove the entry", file, literal)
			}
		}
	}
}
