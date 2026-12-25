package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// TestTestsDoNotAssignPackageVariables keeps tests independent: a test that
// assigns a package-level variable changes it for every other test. Inject the
// dependency instead.
func TestTestsDoNotAssignPackageVariables(t *testing.T) {
	files := token.NewFileSet()
	for _, dir := range sourceDirs(t) {
		paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		parsed := map[string]*ast.File{}
		// Keyed by package too: an external test package has its own scope.
		variables := map[string]bool{}
		for _, path := range paths {
			file, err := parser.ParseFile(files, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			parsed[path] = file
			for _, spec := range packageVariables(file) {
				for _, name := range spec.Names {
					variables[file.Name.Name+"."+name.Name] = true
				}
			}
		}
		for path, file := range parsed {
			if !strings.HasSuffix(path, "_test.go") {
				continue
			}
			local := map[any]bool{}
			for _, spec := range packageVariables(file) {
				local[spec] = true
			}
			ast.Inspect(file, func(node ast.Node) bool {
				for _, target := range assigned(node) {
					root, qualified := rootIdentifier(target)
					if root == nil || root.Name == "_" {
						continue
					}
					// The parser leaves Obj nil for what this file does not
					// declare: another file's variable, or an imported package.
					shared := root.Obj == nil && (qualified || variables[file.Name.Name+"."+root.Name])
					if shared || root.Obj != nil && local[root.Obj.Decl] {
						t.Errorf("%s: assigns package-level variable %s", files.Position(target.Pos()), types.ExprString(target))
					}
				}
				return true
			})
		}
	}
}

// packageVariables returns the package-level var declarations of file.
func packageVariables(file *ast.File) []*ast.ValueSpec {
	var specs []*ast.ValueSpec
	for _, declaration := range file.Decls {
		if general, ok := declaration.(*ast.GenDecl); ok && general.Tok == token.VAR {
			for _, spec := range general.Specs {
				specs = append(specs, spec.(*ast.ValueSpec))
			}
		}
	}
	return specs
}

// assigned returns the expressions node writes to.
func assigned(node ast.Node) []ast.Expr {
	switch statement := node.(type) {
	case *ast.AssignStmt:
		if statement.Tok != token.DEFINE {
			return statement.Lhs
		}
	case *ast.IncDecStmt:
		return []ast.Expr{statement.X}
	case *ast.RangeStmt:
		if statement.Tok == token.ASSIGN {
			return []ast.Expr{statement.Key, statement.Value}
		}
	}
	return nil
}

// rootIdentifier returns the identifier a write to target goes through, and
// whether it is followed by a selector, as in pkg.Name.
func rootIdentifier(target ast.Expr) (*ast.Ident, bool) {
	qualified := false
	for {
		switch expression := target.(type) {
		case *ast.Ident:
			return expression, qualified
		case *ast.SelectorExpr:
			target, qualified = expression.X, true
		case *ast.IndexExpr:
			target = expression.X
		case *ast.StarExpr:
			target = expression.X
		case *ast.ParenExpr:
			target = expression.X
		default:
			return nil, false
		}
	}
}
