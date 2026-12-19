package lint_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"app/internal/tenancy"
	"app/jobs"
)

// The cache, rate limiter and storage disks are shared by every tenant, so
// application code must scope keys and paths with the tenancy helpers. This
// test walks every package and reports what slips through. It reads syntax,
// not types: a key or path passes when it is a tenancy.Key / tenancy.FilePath
// call, or a variable assigned from one in the same function. A path that is
// meant to be shared takes a "// tenancy:shared" comment on the line above or
// the same line.

var skippedDirs = map[string]bool{
	".git": true, ".github": true, "node_modules": true, "vendor": true,
	"public": true, "storage": true, "tests": true,
}

var (
	// Host lookups are cached per host on purpose; the cache migrations create its tables.
	cacheAllowed = map[string]bool{"internal/tenancy": true, "database/migrations": true}
	// Tenant backups are platform data, stored under tenants/{code} explicitly.
	storageAllowed = map[string]bool{"internal/tenancy": true, "actions/tenants": true}
)

var rateFuncs = map[string]bool{"Attempt": true, "Check": true, "Hit": true, "Clear": true}

// Package functions and Disk methods of go.laravel.com/storage whose second
// argument (after ctx) is a path.
var storagePathFuncs = map[string]bool{
	"Put": true, "Get": true, "GetWithLimit": true, "JSON": true, "ReadStream": true, "WriteStream": true,
	"Exists": true, "Missing": true, "Delete": true, "Copy": true, "Move": true, "CopyToDisk": true,
	"MoveToDisk": true, "Size": true, "LastModified": true, "MimeType": true, "Files": true, "AllFiles": true,
	"Directories": true, "AllDirectories": true, "MakeDirectory": true, "DirectoryExists": true,
	"DeleteDirectory": true, "URL": true, "TemporaryURL": true, "TemporaryUploadURL": true, "Metadata": true,
}

func TestApplicationCodeScopesSharedStores(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()
	var issues []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (skippedDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := scan(fset, filepath.ToSlash(rel), src)
		issues = append(issues, found...)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(issues) > 0 {
		t.Fatalf("unscoped shared stores (%d):\n  %s", len(issues), strings.Join(issues, "\n  "))
	}
}

func TestScopeCheckCatchesUnscopedUse(t *testing.T) {
	const header = "package demo\n\nimport (\n\t\"context\"\n\t\"go.laravel.com/rate\"\n\t\"go.laravel.com/storage\"\n\t\"go.laravel.com/model\"\n\t\"app/internal/tenancy\"\n)\n\n"
	cases := []struct {
		name, rel, body string
		issues          int
	}{
		{"bare rate key", "handlers/demo/demo.go", `func f(ctx context.Context) { rate.Hit(ctx, "login", rate.PerMinute(5)) }`, 1},
		{"scoped rate key", "handlers/demo/demo.go", `func f(ctx context.Context) { k := tenancy.Key(ctx, "login"); rate.Hit(ctx, k, rate.PerMinute(5)) }`, 0},
		{"unrelated Key call doesn't count", "handlers/demo/demo.go", `func f(ctx context.Context) { _ = tenancy.Key(ctx, "x"); rate.Hit(ctx, "login", rate.PerMinute(5)) }`, 1},
		{"bare storage path", "modules/demo/demo.go", `func f(ctx context.Context) { storage.Put(ctx, "a.png", nil) }`, 1},
		{"bare disk path", "modules/demo/demo.go", `func f(ctx context.Context) { storage.Use("s3").Delete(ctx, "a.png") }`, 1},
		{"scoped disk path", "modules/demo/demo.go", `func f(ctx context.Context) { storage.Use("s3").Put(ctx, tenancy.FilePath(ctx, "a.png"), nil) }`, 0},
		{"marked shared", "modules/demo/demo.go", "func f(ctx context.Context) {\n\t// tenancy:shared\n\tstorage.Put(ctx, \"robots.txt\", nil)\n}", 0},
		{"other package's Delete", "modules/demo/demo.go", `func f(ctx context.Context, v any) { model.Delete(ctx, v) }`, 0},
		{"allowed package", "actions/tenants/demo.go", `func f(ctx context.Context) { storage.Put(ctx, "tenants/acme/x", nil) }`, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			issues, err := scan(token.NewFileSet(), c.rel, []byte(header+c.body+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			if len(issues) != c.issues {
				t.Fatalf("got %d issues, want %d: %v", len(issues), c.issues, issues)
			}
		})
	}

	issues, _ := scan(token.NewFileSet(), "jobs/demo.go", []byte("package demo\n\nimport \"go.laravel.com/cache\"\n\nvar _ = cache.Get[string]\n"))
	if len(issues) != 1 {
		t.Fatalf("a cache import outside internal/tenancy gave %v, want one issue", issues)
	}

	issues, _ = scan(token.NewFileSet(), "routes/demo.go", []byte("package demo\n\nimport \"go.laravel.com/middleware\"\n\nvar _ = middleware.ThrottlePerMinute(6)\n"))
	if len(issues) != 1 {
		t.Fatalf("middleware.Throttle outside internal/tenancy gave %v, want one issue", issues)
	}

	issues, _ = scan(token.NewFileSet(), "jobs/demo.go", []byte("package demo\n\nimport \"go.laravel.com/queue\"\n\nfunc f(ctx any) { _, _ = queue.Dispatch(ctx, nil) }\n"))
	if len(issues) != 1 {
		t.Fatalf("queue.Dispatch outside internal/tenancy gave %v, want one issue", issues)
	}

	issues, _ = scan(token.NewFileSet(), "internal/tenancy/demo.go", []byte("package demo\n\nimport \"go.laravel.com/queue\"\n\nfunc f(ctx any) { _, _ = queue.Dispatch(ctx, nil) }\n"))
	if len(issues) != 0 {
		t.Fatalf("queue.Dispatch inside internal/tenancy gave %v, want none", issues)
	}
}

// scan reports the unscoped uses of shared stores in one source file.
func scan(fset *token.FileSet, rel string, src []byte) ([]string, error) {
	file, err := parser.ParseFile(fset, rel, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	f := scannedFile{fset: fset, file: file, rel: rel}
	dir := filepath.ToSlash(filepath.Dir(rel))

	var issues []string
	if _, ok := f.importName("go.laravel.com/cache"); ok && !cacheAllowed[dir] {
		issues = append(issues, rel+": imports go.laravel.com/cache; use tenancy.Cache(ctx)")
	}
	if name, ok := f.importName("go.laravel.com/rate"); ok {
		issues = append(issues, f.unscopedArgs(name, rateFuncs, "Key", false)...)
	}
	if name, ok := f.importName("go.laravel.com/storage"); ok && !storageAllowed[dir] {
		issues = append(issues, f.unscopedArgs(name, storagePathFuncs, "FilePath", true)...)
	}
	// Unique locks are process-wide; tenancy.Dispatch stamps the tenant code
	// onto the job so UniqueID can include it.
	if name, ok := f.importName("go.laravel.com/queue"); ok && dir != "internal/tenancy" {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Dispatch" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
				issues = append(issues, fmt.Sprintf("%s: queue.Dispatch; use tenancy.Dispatch", fset.Position(sel.Pos())))
			}
			return true
		})
	}
	// middleware.Throttle keys signed-in users by bare user ID.
	if name, ok := f.importName("go.laravel.com/middleware"); ok && dir != "internal/tenancy" {
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Throttle") {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == name {
					issues = append(issues, fmt.Sprintf("%s: middleware.%s; use tenancy.Throttle", fset.Position(sel.Pos()), sel.Sel.Name))
				}
			}
			return true
		})
	}
	return issues, nil
}

func TestQueuedJobsDeclareTenancyScope(t *testing.T) {
	if err := tenancy.CheckJobs(jobs.All); err != nil {
		t.Fatal(err)
	}
}

type scannedFile struct {
	fset *token.FileSet
	file *ast.File
	rel  string
}

// unscopedArgs reports calls to pkg's funcs whose key or path argument doesn't
// come from tenancy.<helper>. With methods set, calls of those names on any
// value count too, so *storage.Disk methods are checked.
func (f scannedFile) unscopedArgs(pkg string, funcs map[string]bool, helper string, methods bool) []string {
	tenancyName, hasTenancy := f.importName("app/internal/tenancy")
	isHelper := func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok || !hasTenancy {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == tenancyName && sel.Sel.Name == helper
	}

	var issues []string
	for _, decl := range f.file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}

		scoped := map[string]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if assign, ok := n.(*ast.AssignStmt); ok && len(assign.Lhs) == len(assign.Rhs) {
				for i, lhs := range assign.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && isHelper(assign.Rhs[i]) {
						scoped[id.Name] = true
					}
				}
			}
			return true
		})

		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !funcs[sel.Sel.Name] {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && f.isOtherPackage(id.Name, pkg) {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !methods && (!ok || id.Name != pkg) {
				return true
			}

			arg := call.Args[1]
			if id, ok := arg.(*ast.Ident); (ok && scoped[id.Name]) || isHelper(arg) || f.markedShared(call.Pos()) {
				return true
			}
			pos := f.fset.Position(call.Pos())
			issues = append(issues, fmt.Sprintf("%s:%d: %s.%s needs a key or path from tenancy.%s(ctx, …)",
				f.rel, pos.Line, exprName(sel.X), sel.Sel.Name, helper))
			return true
		})
	}
	return issues
}

// isOtherPackage reports whether name is an imported package other than pkg,
// such as model in model.Delete(ctx, &user).
func (f scannedFile) isOtherPackage(name, pkg string) bool {
	if name == pkg {
		return false
	}
	for _, imp := range f.file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if localName(imp, path) == name {
			return true
		}
	}
	return false
}

func (f scannedFile) markedShared(pos token.Pos) bool {
	line := f.fset.Position(pos).Line
	for _, group := range f.file.Comments {
		for _, c := range group.List {
			l := f.fset.Position(c.Pos()).Line
			if (l == line || l == line-1) && strings.Contains(c.Text, "tenancy:shared") {
				return true
			}
		}
	}
	return false
}

func (f scannedFile) importName(path string) (string, bool) {
	for _, imp := range f.file.Imports {
		if got, _ := strconv.Unquote(imp.Path.Value); got == path {
			return localName(imp, path), true
		}
	}
	return "", false
}

func localName(imp *ast.ImportSpec, path string) string {
	if imp.Name != nil {
		return imp.Name.Name
	}
	return path[strings.LastIndex(path, "/")+1:]
}

func exprName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return exprName(e.X) + "." + e.Sel.Name
	case *ast.CallExpr:
		return exprName(e.Fun) + "()"
	}
	return "…"
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatal("go.mod not found")
		}
	}
}
