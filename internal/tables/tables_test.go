// Package tables checks how the pure functions, those in *_logic.go, are
// written and tested: each by tables of inputs and expected results.
package tables

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// outside are the packages that a pure function has no use for. Those with
// both pure and other functions have the other ones listed.
var outside = map[string][]string{
	"os": nil, "os/exec": nil, "os/signal": nil, "io": nil, "bufio": nil, "log": nil, "log/slog": nil,
	"net": nil, "net/http": nil, "math/rand": nil, "math/rand/v2": nil, "crypto/rand": nil, "sync": nil,
	"sync/atomic": nil, "context": nil,
	"time":          {"Now", "Since", "Until", "Sleep", "After", "Tick", "NewTimer", "NewTicker", "LoadLocation", "Local"},
	"fmt":           {"Print", "Printf", "Println", "Scan", "Scanf", "Scanln"},
	"path/filepath": {"Abs", "EvalSymlinks", "Glob", "Walk", "WalkDir"},
	"runtime/debug": {"ReadBuildInfo", "PrintStack", "Stack"},
}

// changing are the functions that change the slice or map they are given.
var changing = []string{
	"append", "clear", "copy", "delete",
	"slices.Sort", "slices.SortFunc", "slices.SortStableFunc", "slices.Reverse", "slices.Delete", "slices.DeleteFunc",
	"slices.Insert", "slices.Replace", "slices.Compact", "slices.CompactFunc", "maps.Copy", "maps.DeleteFunc", "maps.Insert",
}

func TestPureFunctionsAreTestedByTables(t *testing.T) {
	set := token.NewFileSet()
	files := map[string][]*ast.File{} // by the directory
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(path, "_logic") || filepath.Ext(path) != ".go" {
			return err
		}
		file, err := parser.ParseFile(set, path, nil, parser.SkipObjectResolution)
		files[filepath.Dir(path)] = append(files[filepath.Dir(path)], file)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("found no *_logic.go")
	}
	for _, dir := range slices.Sorted(maps.Keys(files)) {
		for _, f := range findings(set, files[dir]) {
			t.Error(f)
		}
	}
}

// findings are what is wrong in the *_logic.go and *_logic_test.go files of
// one directory.
func findings(set *token.FileSet, files []*ast.File) []string {
	var out []string
	say := func(n ast.Node, format string, args ...any) {
		out = append(out, fmt.Sprintf("%s: %s", set.Position(n.Pos()), fmt.Sprintf(format, args...)))
	}
	pure := map[string]*ast.FuncDecl{}
	var tests []*ast.FuncDecl
	for _, file := range files {
		isTest := strings.HasSuffix(set.Position(file.Pos()).Filename, "_test.go")
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			switch {
			case !ok:
			case !isTest:
				pure[fn.Name.Name] = fn
			case strings.HasPrefix(fn.Name.Name, "Test"):
				tests = append(tests, fn)
			default:
				say(fn, "%s is no test: write its values in the tables", fn.Name.Name)
			}
		}
		if !isTest {
			checkOutside(file, say)
		}
	}
	tested := map[string]bool{}
	for _, test := range tests {
		tested[checkTable(test, pure, say)] = true
	}
	for _, name := range slices.Sorted(maps.Keys(pure)) {
		if !tested[name] {
			say(pure[name], "%s has no table", name)
		}
		checkPure(pure[name], say)
	}
	return out
}

type sayFunc func(n ast.Node, format string, args ...any)

func checkOutside(file *ast.File, say sayFunc) {
	for _, spec := range file.Imports {
		path := strings.Trim(spec.Path.Value, `"`)
		if names, listed := outside[path]; listed && names == nil {
			say(spec, "a pure function has no use for %s", path)
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			for path, names := range outside {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == filepath.Base(path) && slices.Contains(names, sel.Sel.Name) {
					say(sel, "a pure function cannot call %s.%s", x.Name, sel.Sel.Name)
				}
			}
		}
		return true
	})
}

// checkPure finds what a function in *_logic.go does besides giving a value.
func checkPure(fn *ast.FuncDecl, say sayFunc) {
	params := map[string]bool{}
	for _, list := range []*ast.FieldList{fn.Recv, fn.Type.Params} {
		if list == nil {
			continue
		}
		for _, field := range list.List {
			if _, ok := field.Type.(*ast.FuncType); ok {
				say(field, "%s takes a function", fn.Name.Name)
			}
			for _, name := range field.Names {
				params[name.Name] = true
			}
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, left := range n.Lhs {
				if _, plain := left.(*ast.Ident); !plain && params[root(left)] {
					say(n, "%s changes what it is given", fn.Name.Name)
				}
			}
		case *ast.IncDecStmt:
			if _, plain := n.X.(*ast.Ident); !plain && params[root(n.X)] {
				say(n, "%s changes what it is given", fn.Name.Name)
			}
		case *ast.CallExpr:
			called := name(n.Fun)
			if called == "panic" {
				say(n, "%s panics", fn.Name.Name)
			}
			if len(n.Args) > 0 && slices.Contains(changing, called) && params[root(n.Args[0])] {
				say(n, "%s changes what it is given with %s", fn.Name.Name, called)
			}
		case *ast.GoStmt, *ast.DeferStmt:
			say(n, "%s does more than give a value", fn.Name.Name)
		}
		return true
	})
}

// checkTable returns the pure function that the test calls. The test is one
// loop over a table, and the loop one call and one comparison.
func checkTable(test *ast.FuncDecl, pure map[string]*ast.FuncDecl, say sayFunc) string {
	if len(test.Body.List) != 1 {
		say(test, "%s is not one loop over a table", test.Name.Name)
		return ""
	}
	loop, ok := test.Body.List[0].(*ast.RangeStmt)
	if !ok {
		say(test, "%s is not one loop over a table", test.Name.Name)
		return ""
	}
	if _, ok := loop.X.(*ast.CompositeLit); !ok {
		say(loop, "%s has its table elsewhere", test.Name.Name)
	}
	if len(loop.Body.List) != 1 {
		say(loop, "%s does more in its loop than one comparison", test.Name.Name)
		return ""
	}
	check, ok := loop.Body.List[0].(*ast.IfStmt)
	if !ok || check.Init == nil || check.Else != nil || len(check.Body.List) != 1 {
		say(loop, "%s has another loop than `if got := f(...); got != want { t.Errorf(...) }`", test.Name.Name)
		return ""
	}
	call, ok := check.Init.(*ast.AssignStmt).Rhs[0].(*ast.CallExpr)
	if !ok || pure[last(call.Fun)] == nil {
		say(check, "%s calls no function of the *_logic.go beside it", test.Name.Name)
		return ""
	}
	under := last(call.Fun)
	if want := "Test" + strings.ToUpper(under[:1]) + under[1:]; !strings.HasPrefix(test.Name.Name, want) {
		say(test, "%s tests %s: name it %s", test.Name.Name, under, want)
	}
	for _, arg := range call.Args {
		if _, ok := arg.(*ast.SelectorExpr); !ok {
			say(arg, "%s puts an argument together: write it in the row", test.Name.Name)
		}
	}
	ast.Inspect(loop.X, func(n ast.Node) bool {
		if n, ok := n.(*ast.CallExpr); ok && pure[last(n.Fun)] != nil {
			say(n, "%s has a row computed by %s", test.Name.Name, last(n.Fun))
		}
		return true
	})
	ast.Inspect(check.Cond, func(n ast.Node) bool {
		if n, ok := n.(*ast.CallExpr); ok && !slices.Contains([]string{"slices.Equal", "maps.Equal", "reflect.DeepEqual"}, name(n.Fun)) && last(n.Fun) != "Error" {
			say(n, "%s compares with %s", test.Name.Name, name(n.Fun))
		}
		return true
	})
	return under
}

// root is the name an expression such as a.b[1].c starts with.
func root(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		default:
			return ""
		}
	}
}

// name is what a call names, with its package if it has one.
func name(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return root(sel.X) + "." + sel.Sel.Name
	}
	return root(e)
}

// last is what a call names without the package or the value it is of.
func last(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return root(e)
}
