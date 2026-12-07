package reviewtransaction

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// shadowMutatingTypes are the authority types a read-only file must not touch.
var shadowMutatingTypes = map[string]bool{
	"CompactState": true,
	"Store":        true,
	"CompactStore": true,
}

// shadowWritePrimitives are filesystem calls, in pkg.Func form, that a
// read-only file must not make.
var shadowWritePrimitives = map[string]bool{
	"os.WriteFile":     true,
	"os.Create":        true,
	"os.OpenFile":      true,
	"os.MkdirAll":      true,
	"os.Mkdir":         true,
	"os.Remove":        true,
	"os.RemoveAll":     true,
	"os.Rename":        true,
	"os.Symlink":       true,
	"os.Link":          true,
	"os.Chmod":         true,
	"os.Truncate":      true,
	"os.WriteAt":       true,
	"ioutil.WriteFile": true,
}

// scanShadowReadOnlySourceFile parses the Go file at path and reports every
// construct that could mutate review authority. Other read-only guards in this
// package call it.
func scanShadowReadOnlySourceFile(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	return scanShadowReadOnlyTree(fset, file), nil
}

func scanShadowReadOnlySource(filename string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}
	return scanShadowReadOnlyTree(fset, file), nil
}

// shadowNamedType unwraps at most one pointer and returns the local type name
// it names, if any.
func shadowNamedType(expr ast.Expr) (name string, pointer bool) {
	if star, ok := expr.(*ast.StarExpr); ok {
		if ident, ok := star.X.(*ast.Ident); ok {
			return ident.Name, true
		}
		return "", true
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name, false
	}
	return "", false
}

func shadowCalleeName(call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return x.Name + "." + sel.Sel.Name
}

func scanShadowReadOnlyTree(fset *token.FileSet, file *ast.File) []string {
	var violations []string
	report := func(pos token.Pos, format string, args ...any) {
		violations = append(violations, fmt.Sprintf("%s: %s", fset.Position(pos), fmt.Sprintf(format, args...)))
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncDecl:
			if n.Recv == nil {
				break
			}
			for _, field := range n.Recv.List {
				if name, pointer := shadowNamedType(field.Type); pointer && shadowMutatingTypes[name] {
					report(n.Pos(), "func %s declares a *%s pointer receiver", n.Name.Name, name)
				}
			}
		case *ast.Field:
			if name, _ := shadowNamedType(n.Type); shadowMutatingTypes[name] {
				report(n.Pos(), "references mutating type %s", name)
			}
		case *ast.ValueSpec:
			if n.Type == nil {
				break
			}
			if name, _ := shadowNamedType(n.Type); shadowMutatingTypes[name] {
				report(n.Pos(), "declares a variable of mutating type %s", name)
			}
		case *ast.CallExpr:
			if name := shadowCalleeName(n); shadowWritePrimitives[name] {
				report(n.Pos(), "calls filesystem write primitive %s", name)
			}
		}
		return true
	})
	return violations
}

func TestShadowReadOnlyGuardCatchesMutationShapes(t *testing.T) {
	const header = "package reviewtransaction\n\n"
	cases := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "clean read-only source",
			body: "import \"context\"\n\n" +
				"func shadowExampleReadOnly(ctx context.Context, repo string) (string, error) {\n" +
				"\toutput, err := runGit(ctx, repo, nil, nil, \"rev-parse\", \"HEAD\")\n" +
				"\treturn string(output), err\n" +
				"}\n",
			want: false,
		},
		{
			name: "declares a *CompactState pointer receiver",
			body: "func (state *CompactState) shadowMutates() error { return nil }\n",
			want: true,
		},
		{
			name: "references the Store type in a parameter",
			body: "func shadowTouchesStore(store Store) error { return nil }\n",
			want: true,
		},
		{
			name: "references the CompactStore type in a variable declaration",
			body: "func shadowTouchesCompactStore() {\n" +
				"\tvar store CompactStore\n" +
				"\t_ = store\n" +
				"}\n",
			want: true,
		},
		{
			name: "calls a filesystem write primitive",
			body: "import \"os\"\n\n" +
				"func shadowWritesAFile() error {\n" +
				"\treturn os.WriteFile(\"path\", nil, 0o644)\n" +
				"}\n",
			want: true,
		},
		{
			name: "calls merge-tree --write-tree via runGit, which is allowed",
			body: "import \"context\"\n\n" +
				"func shadowMergeTree(ctx context.Context, repo, left, right string) ([]byte, error) {\n" +
				"\treturn runGit(ctx, repo, nil, nil, \"merge-tree\", \"--write-tree\", left, right)\n" +
				"}\n",
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			violations, err := scanShadowReadOnlySource("synthetic_shadow_test_input.go", []byte(header+tc.body))
			if err != nil {
				t.Fatalf("scanShadowReadOnlySource: %v", err)
			}
			if (len(violations) > 0) != tc.want {
				t.Fatalf("violations = %v (len=%d), want non-empty=%v", violations, len(violations), tc.want)
			}
		})
	}
}
