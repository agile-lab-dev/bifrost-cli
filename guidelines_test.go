package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// bubbleTeaPath marks the packages whose models follow the Bubble Tea contract.
const bubbleTeaPath = "github.com/charmbracelet/bubbletea"

// effectPackages are the standard packages whose calls do I/O or start processes.
var effectPackages = map[string]bool{"net": true, "net/http": true, "os": true, "os/exec": true}

// pureOSCalls are the os functions that only read the environment.
var pureOSCalls = map[string]bool{"Getenv": true, "LookupEnv": true}

// knownPointerReceivers lists model methods that still take a pointer receiver,
// with the reason. Change each into a value-receiver method that returns the
// updated model, then delete its entry. The test fails on an entry that no
// longer matches, so the list only shrinks.
var knownPointerReceivers = map[string]string{
	"chooserModel.clearSearchOrClosePicker": "mutates the model through a pointer",
	"chooserModel.closePicker":              "mutates the model through a pointer",
	"chooserModel.endSummaryEdit":           "mutates the model through a pointer",
	"chooserModel.fetchModelsCmd":           "pointer receiver on a method that only reads the model",
	"chooserModel.openDashboard":            "mutates the model through a pointer",
	"chooserModel.pickModel":                "mutates the model through a pointer",
	"chooserModel.selectNextModel":          "mutates the model through a pointer",
	"chooserModel.selectPreviousModel":      "mutates the model through a pointer",
	"chooserModel.setClaudeModel":           "mutates the model through a pointer",
	"chooserModel.startSummaryEdit":         "mutates the model through a pointer",
}

// knownEffectfulUpdates lists update functions that reach an effect when they
// run, with the reason. Move the effect into a returned tea.Cmd, then delete
// its entry. The test fails on an entry that no longer matches.
var knownEffectfulUpdates = map[string]string{
	"chooserModel.Update":           "reaches openBrowser through updateKey",
	"chooserModel.updateKey":        "calls updateVirtualKey, which opens the dashboard",
	"chooserModel.updateVirtualKey": "calls openDashboard, which opens the browser",
	"perform handler":               "runs performSummaryAction, which opens the browser",
	"selectRow handler":             "runs performSummaryAction, which opens the browser",
	"readyKeys handler":             "runs performSummaryAction, which opens the browser",
}

// TestBubbleTeaModelsUseValueReceivers keeps Bubble Tea models immutable in the
// way the framework expects: Update returns the new model, so a method that
// changes the model through a pointer hides the change from that contract.
func TestBubbleTeaModelsUseValueReceivers(t *testing.T) {
	found := map[string]string{}
	for _, pkg := range bubbleTeaPackages(t) {
		for key, pos := range pointerModelMethods(pkg.fset, pkg.files) {
			found[key] = pos
		}
	}
	reportAgainstKnown(t, found, knownPointerReceivers,
		"a Bubble Tea model method takes a pointer receiver; return the updated model instead")
}

// TestBubbleTeaUpdatesHaveNoEffects keeps I/O out of update functions. An
// effect in Update blocks the event loop and runs at a time the caller does not
// see. Return a tea.Cmd for it. The literal of a tea.Cmd runs later, so it is not
// checked; a handler literal runs inside Update, so it is.
func TestBubbleTeaUpdatesHaveNoEffects(t *testing.T) {
	found := map[string]string{}
	for _, pkg := range bubbleTeaPackages(t) {
		for key, pos := range effectfulUpdates(pkg.fset, pkg.files) {
			found[key] = pos
		}
	}
	reportAgainstKnown(t, found, knownEffectfulUpdates,
		"an update function reaches an effect (I/O, a process or the network); return a tea.Cmd instead")
}

// TestBubbleTeaChecksFlagWhatTheyClaim runs both checks on a fixture with known
// answers, so a check that stops detecting anything cannot pass silently.
func TestBubbleTeaChecksFlagWhatTheyClaim(t *testing.T) {
	const fixture = `package fixture

import (
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
)

type model struct{}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.open()
	return m, func() tea.Msg { _ = exec.Command("later").Run(); return nil }
}

func (m model) open() { m.launch() }

func (m model) launch() { _ = exec.Command("now").Run() }

func (m model) updateSafe() (tea.Model, tea.Cmd) {
	return m, func() tea.Msg { _ = exec.Command("later").Run(); return nil }
}

func (m *model) set() {}

func handlers() []func(model) (tea.Model, tea.Cmd) {
	return []func(model) (tea.Model, tea.Cmd){
		func(m model) (tea.Model, tea.Cmd) { m.launch(); return m, nil },
		func(m model) (tea.Model, tea.Cmd) { return m, nil },
	}
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "fixture.go", fixture, 0)
	if err != nil {
		t.Fatal(err)
	}
	files := []*ast.File{file}
	if got, want := keysOf(pointerModelMethods(fset, files)), []string{"model.set"}; !equal(got, want) {
		t.Errorf("pointer receivers: got %v, want %v", got, want)
	}
	if got, want := keysOf(effectfulUpdates(fset, files)), []string{"handlers handler", "model.Update"}; !equal(got, want) {
		t.Errorf("effectful updates: got %v, want %v", got, want)
	}
}

// parsedPackage is the non-test source of one directory that imports Bubble Tea.
type parsedPackage struct {
	fset  *token.FileSet
	files []*ast.File
}

// bubbleTeaPackages parses every package of the module that imports Bubble Tea.
func bubbleTeaPackages(t *testing.T) []parsedPackage {
	t.Helper()
	var packages []parsedPackage
	for _, dir := range sourceDirs(t) {
		paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		var files []*ast.File
		uses := false
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
			for _, spec := range file.Imports {
				if p, _ := strconv.Unquote(spec.Path.Value); p == bubbleTeaPath {
					uses = true
				}
			}
		}
		if uses {
			packages = append(packages, parsedPackage{fset: fset, files: files})
		}
	}
	return packages
}

// pointerModelMethods returns the methods with a pointer receiver on each type
// that has a value-receiver Update method, keyed "Type.method".
func pointerModelMethods(fset *token.FileSet, files []*ast.File) map[string]string {
	byType := map[string][]*ast.FuncDecl{}
	models := map[string]bool{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			typeName, _, pointer := receiver(fn)
			byType[typeName] = append(byType[typeName], fn)
			if fn.Name.Name == "Update" && !pointer {
				models[typeName] = true
			}
		}
	}
	found := map[string]string{}
	for typeName := range models {
		for _, fn := range byType[typeName] {
			if _, _, pointer := receiver(fn); pointer {
				found[typeName+"."+fn.Name.Name] = fset.Position(fn.Pos()).String()
			}
		}
	}
	return found
}

// effectfulUpdates returns the update functions (named update* or Update) and
// the update handlers (function literals of type func(T) (tea.Model, tea.Cmd))
// that reach an effect, keyed "Type.name" and "<function> handler". The reach
// follows calls on the receiver, resolved to its type, and calls to plain
// functions of the package. It does not follow a function value that is read
// from a table or a field; each handler is checked where it is written.
func effectfulUpdates(fset *token.FileSet, files []*ast.File) map[string]string {
	var funcs []*ast.FuncDecl
	summaries := map[*ast.FuncDecl]summary{}
	var handlers []handler
	for _, file := range files {
		imports := importNames(file)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			funcs = append(funcs, fn)
			recvType, recv, _ := receiver(fn)
			summaries[fn] = summarize(fn.Body, recvType, recv, imports)
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if lit, ok := node.(*ast.FuncLit); ok && isHandler(lit.Type) {
					litType, litRecv := firstParam(lit.Type)
					handlers = append(handlers, handler{
						key:     funcKey(fn) + " handler",
						pos:     lit.Pos(),
						summary: summarize(lit.Body, litType, litRecv, imports),
					})
				}
				return true
			})
		}
	}
	impure := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, fn := range funcs {
			key := funcKey(fn)
			if impure[key] {
				continue
			}
			s := summaries[fn]
			if s.effect || anyIn(s.callees, impure) {
				impure[key] = true
				changed = true
			}
		}
	}
	found := map[string]string{}
	for _, fn := range funcs {
		name := fn.Name.Name
		if impure[funcKey(fn)] && (name == "Update" || strings.HasPrefix(name, "update")) {
			found[funcKey(fn)] = fset.Position(fn.Pos()).String()
		}
	}
	for _, h := range handlers {
		if h.summary.effect || anyIn(h.summary.callees, impure) {
			found[h.key] = fset.Position(h.pos).String()
		}
	}
	return found
}

// handler is a function literal of the Ready-screen shape, which Update runs.
type handler struct {
	key     string
	pos     token.Pos
	summary summary
}

// isHandler reports whether a function type is func(T) (tea.Model, tea.Cmd).
func isHandler(ft *ast.FuncType) bool {
	if ft.Results == nil || len(ft.Results.List) != 2 {
		return false
	}
	model, ok := ft.Results.List[0].Type.(*ast.SelectorExpr)
	if !ok || model.Sel.Name != "Model" {
		return false
	}
	pkg, ok := model.X.(*ast.Ident)
	return ok && pkg.Name == "tea"
}

// firstParam returns the type name and the name of the first parameter of ft.
func firstParam(ft *ast.FuncType) (typeName, name string) {
	if ft.Params == nil || len(ft.Params.List) == 0 {
		return "", ""
	}
	field := ft.Params.List[0]
	if ident, ok := field.Type.(*ast.Ident); ok {
		typeName = ident.Name
	}
	if len(field.Names) > 0 {
		name = field.Names[0].Name
	}
	return typeName, name
}

// summary is what a function body does when it runs, not inside the literals it returns.
type summary struct {
	effect  bool     // calls an effect package directly
	callees []string // keys of same-package functions it calls
}

// summarize records the effects and the same-package calls of body, where recv
// is the name of a variable of type recvType.
func summarize(body ast.Node, recvType, recv string, imports map[string]string) summary {
	var s summary
	walkCalls(body, func(call *ast.CallExpr) {
		switch callee := call.Fun.(type) {
		case *ast.Ident:
			s.callees = append(s.callees, callee.Name) // a plain function
		case *ast.SelectorExpr:
			x, ok := callee.X.(*ast.Ident)
			if !ok {
				return
			}
			if path, imported := imports[x.Name]; imported && x.Obj == nil {
				if effectPackages[path] && (path != "os" || !pureOSCalls[callee.Sel.Name]) {
					s.effect = true
				}
				return
			}
			if recv != "" && x.Name == recv {
				s.callees = append(s.callees, keyOf(recvType, callee.Sel.Name))
			}
		}
	})
	return s
}

// walkCalls visits each call in body, except the calls inside function literals,
// which run when the caller invokes the literal, not when the body runs.
func walkCalls(body ast.Node, visit func(*ast.CallExpr)) {
	ast.Inspect(body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			visit(node)
		}
		return true
	})
}

// importNames maps each name a file uses for an import to its path.
func importNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		name := filepath.Base(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = path
	}
	return names
}

// receiver returns the receiver's type name, its variable name and whether it is a pointer.
func receiver(fn *ast.FuncDecl) (typeName, name string, pointer bool) {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return "", "", false
	}
	field := fn.Recv.List[0]
	expr := field.Type
	if star, ok := expr.(*ast.StarExpr); ok {
		pointer, expr = true, star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		typeName = ident.Name
	}
	if len(field.Names) > 0 {
		name = field.Names[0].Name
	}
	return typeName, name, pointer
}

// reportAgainstKnown fails for each finding that is not listed and for each listed
// entry that no longer matches. Keys are reported in sorted order.
func reportAgainstKnown(t *testing.T, found map[string]string, known map[string]string, hint string) {
	t.Helper()
	for _, key := range keysOf(found) {
		if _, ok := known[key]; !ok {
			t.Errorf("%s: %s: %s", found[key], key, hint)
		}
	}
	for _, key := range keysOf(known) {
		if _, ok := found[key]; !ok {
			t.Errorf("%s is listed as known but no longer matches; delete its entry", key)
		}
	}
}

// funcKey is the key of fn: "Type.name" for a method, the name for a plain function.
func funcKey(fn *ast.FuncDecl) string {
	typeName, _, _ := receiver(fn)
	return keyOf(typeName, fn.Name.Name)
}

func keyOf(typeName, name string) string {
	if typeName == "" {
		return name
	}
	return typeName + "." + name
}

func anyIn(names []string, set map[string]bool) bool {
	for _, name := range names {
		if set[name] {
			return true
		}
	}
	return false
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
