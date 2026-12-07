package reviewtransaction

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// legacyRetainedReadSymbols lists, per file, the legacy read symbols that
// design decision D5 keeps alive.
var legacyRetainedReadSymbols = map[string][]string{
	"candidate_decline.go": {"parseCandidateDeclineAuthorization"},
}

// legacyRetiredMutationVerbs must stay unreachable from the CLI dispatch.
var legacyRetiredMutationVerbs = []string{
	"reconcile-authority",
	"reconcile-authority-batch",
	"quarantine-legacy",
	"quarantine-legacy-fix-scope",
	"repair-legacy-alias",
	"dispose-result",
}

// liveCompactV2Verbs must stay reachable from the CLI dispatch.
var liveCompactV2Verbs = []string{"invalidate", "abandon", "recover", "reclaim", "reopen-results"}

const reviewFacadePath = "../cli/review_facade.go"

var reviewDispatchFunctions = []string{"runReviewCommand", "runReviewCommandContext"}

// declaredIdentifiers collects function, type and value names declared
// anywhere in the file. It is coarse on purpose.
func declaredIdentifiers(path string) (map[string]bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	declared := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncDecl:
			declared[n.Name.Name] = true
		case *ast.TypeSpec:
			declared[n.Name.Name] = true
		case *ast.ValueSpec:
			for _, name := range n.Names {
				declared[name.Name] = true
			}
		}
		return true
	})
	return declared, nil
}

// caseLiterals returns the string literals of every case clause inside the
// bodies of functions named funcName, in walk order.
func caseLiterals(path, funcName string) ([]string, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	var literals []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != funcName || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			clause, ok := node.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, expr := range clause.List {
				if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					literals = append(literals, strings.Trim(lit.Value, "\""))
				}
			}
			return true
		})
	}
	return literals, nil
}

func reachableVerbs(t *testing.T) map[string]bool {
	t.Helper()
	reachable := map[string]bool{}
	for _, fn := range reviewDispatchFunctions {
		literals, err := caseLiterals(reviewFacadePath, fn)
		if err != nil {
			t.Fatalf("scan dispatch function %s: %v", fn, err)
		}
		for _, lit := range literals {
			reachable[lit] = true
		}
	}
	return reachable
}

func TestLegacyReadOnlyGuardRetainedSymbolsDeclared(t *testing.T) {
	for file, symbols := range legacyRetainedReadSymbols {
		t.Run(file, func(t *testing.T) {
			declared, err := declaredIdentifiers(file)
			if err != nil {
				t.Fatalf("parse %s: %v", file, err)
			}
			for _, symbol := range symbols {
				if !declared[symbol] {
					t.Fatalf("%s no longer declares retained read symbol %q (D5 requires it to survive every legacy-mutation deletion slice)", file, symbol)
				}
			}
		})
	}
}

func TestLegacyReadOnlyGuardMutationVerbsUnreachable(t *testing.T) {
	reachable := reachableVerbs(t)
	var stillReachable []string
	for _, verb := range legacyRetiredMutationVerbs {
		if reachable[verb] {
			stillReachable = append(stillReachable, verb)
		}
	}
	if len(stillReachable) > 0 {
		t.Fatalf("retired verbs still reachable from review_facade.go dispatch: %v (each one this wave retired must stay unreachable)", stillReachable)
	}
}

func TestLegacyReadOnlyGuardLiveCompactV2VerbsRemainReachable(t *testing.T) {
	reachable := reachableVerbs(t)
	var missing []string
	for _, verb := range liveCompactV2Verbs {
		if !reachable[verb] {
			missing = append(missing, verb)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("compact-v2 mutation verbs still live after G2a3 retired dispose-result are no longer reachable from review_facade.go dispatch: %v (either this was an unintentional deletion, or the verb genuinely retired -- move it to legacyRetiredMutationVerbs with the written reason in the same slice)", missing)
	}
}
