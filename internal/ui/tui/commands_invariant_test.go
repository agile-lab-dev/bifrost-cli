package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const (
	// bubbleteaPath is the module every command closure comes from. depguard
	// confines it to internal/ui, so walking internal/ui sees every file that
	// could hold one.
	bubbleteaPath = "github.com/charmbracelet/bubbletea"
	// bubbleteaPackage is the package's own name, for a file that imports it
	// without an alias.
	bubbleteaPackage = "bubbletea"
	// commandsFile is the only file a command closure may live in: each
	// wrapper there visibly calls the capability it captured.
	commandsFile = "chooser_commands.go"
)

// TestMsgClosuresAreCentralizedAndDoWork keeps the two invariants a dead
// command once broke: the worktree list shipped a func() tea.Msg that only
// packaged its inputs and never called the flow, and no test saw it, because
// tests assert a command was sent and never run it. So a function that takes
// no arguments and returns a bubbletea Msg, a tea.Cmd by shape, may live only
// in commandsFile, and its body must call something. A lint rule would need a
// custom golangci plugin; a test reads the sources the way
// architecture_test.go does.
func TestMsgClosuresAreCentralizedAndDoWork(t *testing.T) {
	fset := token.NewFileSet()
	walkErr := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != ".." && (strings.HasPrefix(name, ".") || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		pkg := bubbleteaName(file)
		if pkg == "" {
			return nil
		}
		ast.Inspect(file, func(node ast.Node) bool {
			var kind string
			var fn *ast.FuncType
			var body *ast.BlockStmt
			switch found := node.(type) {
			case *ast.FuncDecl:
				kind, fn, body = "func", found.Type, found.Body
			case *ast.FuncLit:
				kind, fn, body = "closure", found.Type, found.Body
			default:
				return true
			}
			if !returnsMsg(fn, pkg) {
				return true
			}
			at := fset.Position(node.Pos())
			if name := filepath.Base(at.Filename); name != commandsFile {
				t.Errorf("%s: %s func() %s.Msg outside %s; build commands in %s, where every wrapper visibly calls what it asks",
					at, kind, pkg, commandsFile, commandsFile)
			}
			if !callsSomething(body) {
				t.Errorf("%s: %s func() %s.Msg calls nothing; it packages its inputs into a message and runs no effect",
					at, kind, pkg)
			}
			return true
		})
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
}

// bubbleteaName returns the identifier file uses for the bubbletea package:
// its alias, or the package's own name when the import has none. "" means the
// file does not import it.
func bubbleteaName(file *ast.File) string {
	for _, imported := range file.Imports {
		if strings.Trim(imported.Path.Value, `"`) != bubbleteaPath {
			continue
		}
		if imported.Name == nil {
			return bubbleteaPackage
		}
		return imported.Name.Name
	}
	return ""
}

// returnsMsg reports whether fn takes no arguments and returns one value of
// pkg.Msg, which is exactly the type tea.Cmd asks for.
func returnsMsg(fn *ast.FuncType, pkg string) bool {
	if countFields(fn.Params) != 0 {
		return false
	}
	if countFields(fn.Results) != 1 {
		return false
	}
	selector, ok := fn.Results.List[0].Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	qualifier, ok := selector.X.(*ast.Ident)
	return ok && qualifier.Name == pkg && selector.Sel.Name == "Msg"
}

// countFields counts the arguments or results of a field list: a field without
// names is one, a field with names is one each.
func countFields(fields *ast.FieldList) int {
	if fields == nil {
		return 0
	}
	count := 0
	for _, field := range fields.List {
		count += max(1, len(field.Names))
	}
	return count
}

// callsSomething reports whether body contains at least one function call.
func callsSomething(body *ast.BlockStmt) bool {
	called := false
	ast.Inspect(body, func(node ast.Node) bool {
		if _, ok := node.(*ast.CallExpr); ok {
			called = true
		}
		return !called
	})
	return called
}
