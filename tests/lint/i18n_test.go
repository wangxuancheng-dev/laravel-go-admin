package lint_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"app/models"
)

// Server copy reaches people through internal/i18n, so a flash or field error
// must name a catalog key rather than carry English, and a raw err.Error() goes
// into a key's {detail} rather than standing as the whole flash. Plugins have their own
// go.mod and can't import the app; the make:module scaffold keeps its copy in a
// template string, which this syntax check doesn't see.
func TestServerCopyGoesThroughI18n(t *testing.T) {
	root := moduleRoot(t)
	var issues []string
	walkGo(t, root, false, func(rel string, src []byte) error {
		if strings.HasPrefix(rel, "internal/i18n/") {
			return nil
		}
		found, err := scanCopy(token.NewFileSet(), rel, src)
		issues = append(issues, found...)
		return err
	})
	if len(issues) > 0 {
		t.Fatalf("English passed straight to a response (%d); use i18n.Flash / i18n.Invalid / i18n.Msg with a key:\n  %s",
			len(issues), strings.Join(issues, "\n  "))
	}
}

// Every literal key handed to i18n must be in the catalog, and every fill name
// must be a {placeholder} in its English text: a missing key shows the key
// itself to people, and an unknown fill name is dropped without a word.
func TestI18nKeysAreInTheCatalog(t *testing.T) {
	root := moduleRoot(t)
	catalog := readCatalog(t, filepath.Join(root, "lang", "en.json"))
	var issues []string
	walkGo(t, root, true, func(rel string, src []byte) error {
		if strings.HasPrefix(rel, "internal/i18n/") {
			return nil
		}
		found, err := scanKeys(token.NewFileSet(), rel, src, catalog)
		issues = append(issues, found...)
		return err
	})
	if len(issues) > 0 {
		t.Fatalf("i18n keys not matching the catalog (%d):\n  %s", len(issues), strings.Join(issues, "\n  "))
	}
}

// Operation messages name their kind by operation.<kind>, which is built at
// run time, so the key check above can't see it.
func TestEveryOperationKindHasALabel(t *testing.T) {
	catalog := readCatalog(t, filepath.Join(moduleRoot(t), "lang", "en.json"))
	for _, kind := range models.OperationKinds {
		if _, ok := catalog["operation."+kind]; !ok {
			t.Errorf("operation.%s is not in lang/en.json", kind)
		}
	}
}

func TestI18nChecksCatchStrayCopy(t *testing.T) {
	const header = "package demo\n\nimport (\n\t\"fmt\"\n\t\"go.laravel.com/inertia\"\n\t\"go.laravel.com/validation\"\n\t\"go.laravel.com/web\"\n\t\"app/internal/i18n\"\n)\n\n"
	catalog := map[string]string{"demo.saved": "Saved.", "demo.failed": "Failed: {detail}"}
	cases := []struct {
		name, body string
		copy, keys int
	}{
		{"English flash", `func f(r *web.Request) { inertia.Flash(r, "status", "Saved.") }`, 1, 0},
		{"built flash", `func f(r *web.Request, n int) { inertia.Flash(r, "status", fmt.Sprintf("%d saved.", n)) }`, 1, 0},
		{"joined flash", `func f(r *web.Request, err error) { inertia.Flash(r, "error", "Failed: "+err.Error()) }`, 1, 0},
		{"English invalid", `func f() *web.Response { return web.Invalid("name", "Taken.") }`, 1, 0},
		{"error as flash", `func f(r *web.Request, err error) { inertia.Flash(r, "error", err.Error()) }`, 1, 0},
		{"English field error", `func f() error { return &web.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{"Taken."}}}} }`, 1, 0},
		{"keyed field error", `func f() error { return &web.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{i18n.Msg("demo.saved")}}}} }`, 0, 0},
		{"relayed field error", `func f(err error) error { return &web.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{err.Error()}}}} }`, 0, 0},
		{"translated flash", `func f(r *web.Request) { inertia.Flash(r, "status", i18n.T(r, "demo.saved")) }`, 0, 0},
		{"raw value", `func f(r *web.Request, link string) { inertia.Flash(r, "invite_link", link) }`, 0, 0},
		{"keyed flash", `func f(r *web.Request) { i18n.Flash(r, "status", "demo.saved") }`, 0, 0},
		{"unknown key", `func f(r *web.Request) { i18n.Flash(r, "status", "demo.gone") }`, 0, 1},
		{"unknown key in T", `func f(r *web.Request) string { return i18n.T(r, "demo.gone") }`, 0, 1},
		{"unknown key in stored text", `func f() i18n.Text { return i18n.Key("demo.gone") }`, 0, 1},
		{"unknown fill name in stored text", `func f() i18n.Text { return i18n.Key("demo.failed", "reason", "x") }`, 0, 1},
		{"filled key", `func f(r *web.Request, err error) { i18n.Flash(r, "error", "demo.failed", "detail", err.Error()) }`, 0, 0},
		{"unknown fill name", `func f(r *web.Request, err error) { i18n.Flash(r, "error", "demo.failed", "reason", err.Error()) }`, 0, 1},
		{"odd fill", `func f(r *web.Request) { i18n.Flash(r, "error", "demo.failed", "detail") }`, 0, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := []byte(header + c.body + "\n")
			copyIssues, err := scanCopy(token.NewFileSet(), "handlers/demo/demo.go", src)
			if err != nil {
				t.Fatal(err)
			}
			keyIssues, err := scanKeys(token.NewFileSet(), "handlers/demo/demo.go", src, catalog)
			if err != nil {
				t.Fatal(err)
			}
			if len(copyIssues) != c.copy || len(keyIssues) != c.keys {
				t.Fatalf("got copy %v and keys %v, want %d and %d", copyIssues, keyIssues, c.copy, c.keys)
			}
		})
	}
}

// walkGo hands every application .go file to visit, with its slash path
// relative to root. Test files are included only when withTests is set.
func walkGo(t *testing.T, root string, withTests bool, visit func(rel string, src []byte) error) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (name == "plugins" || name == "node_modules" || name == "vendor" || name == "storage" ||
				name == "public" || strings.HasPrefix(name, ".") || (!withTests && name == "tests")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || (!withTests && strings.HasSuffix(path, "_test.go")) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		return visit(filepath.ToSlash(rel), src)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// scanCopy reports inertia.Flash messages and web.Invalid errors built from
// string literals, flashes that are a bare err.Error(), and field-error
// Messages written as literals. Literals inside i18n calls are keys, so they
// don't count. A field error may relay err.Error() from a plugin, which has no
// catalog of its own.
func scanCopy(fset *token.FileSet, rel string, src []byte) ([]string, error) {
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		return nil, err
	}
	f := scannedFile{fset: fset, file: file, rel: rel}
	inertiaName, hasInertia := f.importName("go.laravel.com/inertia")
	webName, hasWeb := f.importName("go.laravel.com/web")
	i18nName, _ := f.importName("app/internal/i18n")

	var issues []string
	ast.Inspect(file, func(n ast.Node) bool {
		if kv, ok := n.(*ast.KeyValueExpr); ok && exprName(kv.Key) == "Messages" && hasLiteral(kv.Value, i18nName) {
			issues = append(issues, fmt.Sprintf("%s:%d: field error Messages", rel, fset.Position(kv.Pos()).Line))
			return true
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		pkg, fn := selector(call)
		var msg ast.Expr
		switch {
		case hasInertia && pkg == inertiaName && fn == "Flash" && len(call.Args) == 3:
			msg = call.Args[2]
			if isErrorCall(msg) {
				issues = append(issues, fmt.Sprintf("%s:%d: %s.%s with err.Error()", rel, fset.Position(call.Pos()).Line, pkg, fn))
				return true
			}
		case hasWeb && pkg == webName && fn == "Invalid" && len(call.Args) == 2:
			msg = call.Args[1]
		default:
			return true
		}
		if hasLiteral(msg, i18nName) {
			issues = append(issues, fmt.Sprintf("%s:%d: %s.%s", rel, fset.Position(call.Pos()).Line, pkg, fn))
		}
		return true
	})
	return issues, nil
}

func isErrorCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Error"
}

func hasLiteral(e ast.Expr, i18nName string) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if pkg, _ := selector(call); pkg == i18nName {
				return false
			}
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			found = true
		}
		return !found
	})
	return found
}

// keyArg is where each i18n function takes its key; fill pairs follow it.
var keyArg = map[string]int{"Msg": 0, "En": 0, "Key": 0, "NewError": 0, "T": 1, "Flash": 2, "Invalid": 2}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

func scanKeys(fset *token.FileSet, rel string, src []byte, catalog map[string]string) ([]string, error) {
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		return nil, err
	}
	i18nName, ok := scannedFile{file: file}.importName("app/internal/i18n")
	if !ok {
		return nil, nil
	}

	var issues []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		pkg, fn := selector(call)
		at, known := keyArg[fn]
		if pkg != i18nName || !known || len(call.Args) <= at || call.Ellipsis.IsValid() {
			return true
		}
		key, ok := stringLit(call.Args[at])
		if !ok {
			return true
		}
		where := fmt.Sprintf("%s:%d: ", rel, fset.Position(call.Pos()).Line)
		english, ok := catalog[key]
		if !ok {
			issues = append(issues, where+strconv.Quote(key)+" is not in lang/en.json")
			return true
		}
		fills := call.Args[at+1:]
		if len(fills)%2 != 0 {
			issues = append(issues, where+strconv.Quote(key)+" has a fill name without a value")
			return true
		}
		names := map[string]bool{}
		for _, m := range placeholder.FindAllStringSubmatch(english, -1) {
			names[m[1]] = true
		}
		for i := 0; i < len(fills); i += 2 {
			if name, ok := stringLit(fills[i]); ok && !names[name] {
				issues = append(issues, where+strconv.Quote(key)+" has no {"+name+"} placeholder")
			}
		}
		return true
	})
	return issues, nil
}

// readCatalog reads lang/en.json: key -> English text.
func readCatalog(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]string
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if len(catalog) == 0 {
		t.Fatalf("no messages in %s", path)
	}
	return catalog
}

func selector(call *ast.CallExpr) (pkg, fn string) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", ""
	}
	return id.Name, sel.Sel.Name
}

func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}
