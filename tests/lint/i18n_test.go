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

// Server copy is English that go.laravel.com/lang translates, so a flash or
// field error must go through lang.Get (or the i18n helpers that call it)
// rather than carry English as it is, and a raw err.Error() goes into a
// text's :detail rather than standing as the whole flash. Plugins have their
// own go.mod and can't import the app; the make:module scaffold keeps its copy
// in a template string, which this syntax check doesn't see.
func TestServerCopyGoesThroughLang(t *testing.T) {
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
		t.Fatalf("English passed straight to a response (%d); use i18n.Flash / i18n.Invalid / lang.Get:\n  %s",
			len(issues), strings.Join(issues, "\n  "))
	}
}

// Every literal handed to translation must be translated in lang/zh.json,
// the complete translation (other languages may be partial and fall back to
// English), and every fill name must be a :placeholder in it: untranslated
// text shows English to people, and an unknown fill name is dropped without a
// word.
func TestCopyIsTranslated(t *testing.T) {
	root := moduleRoot(t)
	catalogs := readCatalogs(t, filepath.Join(root, "lang"), "zh.json")
	var issues []string
	walkGo(t, root, true, func(rel string, src []byte) error {
		if strings.HasPrefix(rel, "internal/i18n/") {
			return nil
		}
		found, err := scanTexts(token.NewFileSet(), rel, src, catalogs)
		issues = append(issues, found...)
		return err
	})
	if len(issues) > 0 {
		t.Fatalf("copy not matching the lang files (%d):\n  %s", len(issues), strings.Join(issues, "\n  "))
	}
}

// Operation messages name their kind through models.OperationLabels, looked
// up at run time, so the check above can't see it.
func TestEveryOperationKindHasALabel(t *testing.T) {
	catalogs := readCatalogs(t, filepath.Join(moduleRoot(t), "lang"), "zh.json")
	for _, kind := range models.OperationKinds {
		label, ok := models.OperationLabels[kind]
		if !ok {
			t.Errorf("operation kind %q has no models.OperationLabels entry", kind)
			continue
		}
		for name, catalog := range catalogs {
			if _, ok := catalog[label]; !ok {
				t.Errorf("%s: %q is not translated", name, label)
			}
		}
	}
}

func TestI18nChecksCatchStrayCopy(t *testing.T) {
	const header = "package demo\n\nimport (\n\t\"fmt\"\n\t\"go.laravel.com/inertia\"\n\t\"go.laravel.com/lang\"\n\t\"go.laravel.com/validation\"\n\t\"go.laravel.com/validation/rule\"\n\t\"go.laravel.com/web\"\n\t\"app/internal/i18n\"\n)\n\n"
	catalogs := map[string]map[string]string{"zh.json": {"Saved.": "已保存。", "Failed: :detail": "失败：:detail"}}
	cases := []struct {
		name, body  string
		copy, texts int
	}{
		{"English flash", `func f(r *web.Request) { inertia.Flash(r, "status", "Saved.") }`, 1, 0},
		{"built flash", `func f(r *web.Request, n int) { inertia.Flash(r, "status", fmt.Sprintf("%d saved.", n)) }`, 1, 0},
		{"joined flash", `func f(r *web.Request, err error) { inertia.Flash(r, "error", "Failed: "+err.Error()) }`, 1, 0},
		{"English invalid", `func f() *web.Response { return web.Invalid("name", "Taken.") }`, 1, 0},
		{"error as flash", `func f(r *web.Request, err error) { inertia.Flash(r, "error", err.Error()) }`, 1, 0},
		{"translated flash", `func f(r *web.Request) { inertia.Flash(r, "status", lang.Get(r, "Saved.")) }`, 0, 0},
		{"raw value", `func f(r *web.Request, link string) { inertia.Flash(r, "invite_link", link) }`, 0, 0},
		{"helper flash", `func f(r *web.Request) { i18n.Flash(r, "status", "Saved.") }`, 0, 0},
		{"field error", `func f() error { return &web.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{"Saved."}}}} }`, 0, 0},
		{"untranslated field error", `func f() error { return &web.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{"Taken."}}}} }`, 0, 1},
		{"relayed field error", `func f(err error) error { return &web.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{err.Error()}}}} }`, 0, 0},
		{"untranslated rule message", `func f() rule.Rule { return rule.Required.Message("Taken.") }`, 0, 1},
		{"untranslated flash", `func f(r *web.Request) { i18n.Flash(r, "status", "Gone.") }`, 0, 1},
		{"untranslated lang.Get", `func f(r *web.Request) string { return lang.Get(r, "Gone.") }`, 0, 1},
		{"untranslated stored text", `func f() i18n.Text { return i18n.Key("Gone.") }`, 0, 1},
		{"unknown fill name in stored text", `func f() i18n.Text { return i18n.Key("Failed: :detail", "reason", "x") }`, 0, 1},
		{"filled text", `func f(r *web.Request, err error) { i18n.Flash(r, "error", "Failed: :detail", "detail", err.Error()) }`, 0, 0},
		{"unknown fill name", `func f(r *web.Request, err error) { i18n.Flash(r, "error", "Failed: :detail", "reason", err.Error()) }`, 0, 1},
		{"odd fill", `func f(r *web.Request) { i18n.Flash(r, "error", "Failed: :detail", "detail") }`, 0, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := []byte(header + c.body + "\n")
			copyIssues, err := scanCopy(token.NewFileSet(), "handlers/demo/demo.go", src)
			if err != nil {
				t.Fatal(err)
			}
			textIssues, err := scanTexts(token.NewFileSet(), "handlers/demo/demo.go", src, catalogs)
			if err != nil {
				t.Fatal(err)
			}
			if len(copyIssues) != c.copy || len(textIssues) != c.texts {
				t.Fatalf("got copy %v and texts %v, want %d and %d", copyIssues, textIssues, c.copy, c.texts)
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
// string literals that skip translation, and flashes that are a bare
// err.Error(). Literals inside lang and i18n calls are translated, so they
// don't count.
func scanCopy(fset *token.FileSet, rel string, src []byte) ([]string, error) {
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		return nil, err
	}
	f := scannedFile{fset: fset, file: file, rel: rel}
	inertiaName, hasInertia := f.importName("go.laravel.com/inertia")
	webName, hasWeb := f.importName("go.laravel.com/web")
	translators := translatorNames(f)

	var issues []string
	ast.Inspect(file, func(n ast.Node) bool {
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
		if hasLiteral(msg, translators) {
			issues = append(issues, fmt.Sprintf("%s:%d: %s.%s", rel, fset.Position(call.Pos()).Line, pkg, fn))
		}
		return true
	})
	return issues, nil
}

func translatorNames(f scannedFile) map[string]bool {
	names := map[string]bool{}
	for _, path := range []string{"go.laravel.com/lang", "app/internal/i18n"} {
		if name, ok := f.importName(path); ok {
			names[name] = true
		}
	}
	return names
}

func isErrorCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Error"
}

func hasLiteral(e ast.Expr, translators map[string]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if pkg, _ := selector(call); translators[pkg] {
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

// textArg is where each translating function takes its text; fill pairs
// follow it.
var textArg = map[string]map[string]int{
	"go.laravel.com/lang": {"Get": 1},
	"go.laravel.com/auth": {"Deny": 0},
	"app/internal/i18n":   {"En": 0, "Key": 0, "NewError": 0, "Flash": 2, "Invalid": 2},
}

var placeholder = regexp.MustCompile(`:([a-z_]+)`)

// scanTexts checks the text of each translating call, each rule's
// .Message("...") and each literal field-error message (which the error
// Render hook translates) against catalogs.
func scanTexts(fset *token.FileSet, rel string, src []byte, catalogs map[string]map[string]string) ([]string, error) {
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		return nil, err
	}
	f := scannedFile{fset: fset, file: file, rel: rel}
	funcs := map[string]map[string]int{}
	for path, fns := range textArg {
		if name, ok := f.importName(path); ok {
			funcs[name] = fns
		}
	}
	_, hasValidation := f.importName("go.laravel.com/validation/rule")

	var issues []string
	check := func(pos token.Pos, text string, fills []ast.Expr) {
		where := fmt.Sprintf("%s:%d: ", rel, fset.Position(pos).Line)
		for name, catalog := range catalogs {
			if _, ok := catalog[text]; !ok {
				issues = append(issues, where+strconv.Quote(text)+" is not translated in lang/"+name)
			}
		}
		if len(fills)%2 != 0 {
			issues = append(issues, where+strconv.Quote(text)+" has a fill name without a value")
			return
		}
		names := map[string]bool{}
		for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
			names[m[1]] = true
		}
		for i := 0; i < len(fills); i += 2 {
			if name, ok := stringLit(fills[i]); ok && !names[name] {
				issues = append(issues, where+strconv.Quote(text)+" has no :"+name+" placeholder")
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if kv, ok := n.(*ast.KeyValueExpr); ok && exprName(kv.Key) == "Messages" {
			if list, ok := kv.Value.(*ast.CompositeLit); ok {
				for _, el := range list.Elts {
					if text, ok := stringLit(el); ok {
						check(el.Pos(), text, nil)
					}
				}
			}
			return true
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || call.Ellipsis.IsValid() {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && hasValidation && sel.Sel.Name == "Message" && len(call.Args) == 1 {
			if text, ok := stringLit(call.Args[0]); ok {
				check(call.Pos(), text, nil)
			}
			return true
		}
		pkg, fn := selector(call)
		at, known := funcs[pkg][fn]
		if !known || len(call.Args) <= at {
			return true
		}
		if text, ok := stringLit(call.Args[at]); ok {
			check(call.Pos(), text, call.Args[at+1:])
		}
		return true
	})
	return issues, nil
}

// readCatalogs reads the named lang files: file name -> English text ->
// translation. Plural entries count as translated.
func readCatalogs(t *testing.T, dir string, names ...string) map[string]map[string]string {
	t.Helper()
	catalogs := map[string]map[string]string{}
	for _, name := range names {
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var entries map[string]any
		if err := json.Unmarshal(raw, &entries); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		catalog := map[string]string{}
		for text, entry := range entries {
			if s, ok := entry.(string); !ok || s != "" {
				catalog[text], _ = entry.(string)
			}
		}
		catalogs[filepath.Base(path)] = catalog
	}
	return catalogs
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
