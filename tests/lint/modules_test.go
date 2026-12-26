package lint_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// foundationModules are part of the app, so any code may import them. Every
// other module is a feature module (docs/modules.md).
var foundationModules = []string{"core", "platform", "settings", "media", "approvals", "payments", "privacy"}

// Only bootstrap and commands import a feature module, and another feature
// module may once its package comment names it. Tests may import any.
func TestFeatureModulesAreImportedOnlyWhereAllowed(t *testing.T) {
	root := moduleRoot(t)
	docs := map[string]string{}      // module -> its package comments
	imports := map[string][]string{} // package dir -> import paths
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (slices.Contains([]string{"plugins", "tests", "node_modules", "vendor"}, d.Name()) || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(rel)
		if name := moduleName(dir); name != "" {
			docs[name] += file.Doc.Text()
		}
		for _, imp := range file.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			imports[dir] = append(imports[dir], p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var issues []string
	for dir, paths := range imports {
		for _, p := range paths {
			if issue := moduleImportIssue(dir, p, docs); issue != "" {
				issues = append(issues, issue)
			}
		}
	}
	slices.Sort(issues)
	for _, issue := range slices.Compact(issues) {
		t.Error(issue)
	}
}

func TestModuleCheckCatchesForbiddenImports(t *testing.T) {
	docs := map[string]string{"members": "It depends on orders.", "wallet": "Nothing about reorders."}
	for _, c := range []struct {
		dir, path string
		bad       bool
	}{
		{"handlers/users", "app/modules/settings", false},
		{"bootstrap", "app/modules/orders", false},
		{"commands", "app/modules/orders", false},
		{"modules/orders/sub", "app/modules/orders", false},
		{"modules/members", "app/modules/orders", false},
		{"modules/wallet", "app/modules/orders", true},
		{"modules/payments", "app/modules/orders", true},
		{"database/factories", "app/modules/orders", true},
	} {
		if got := moduleImportIssue(c.dir, c.path, docs); (got != "") != c.bad {
			t.Errorf("%s importing %s: issue %q, want one: %v", c.dir, c.path, got, c.bad)
		}
	}
}

// moduleImportIssue says why dir may not import path, or "" when it may.
func moduleImportIssue(dir, path string, docs map[string]string) string {
	target := moduleName(strings.TrimPrefix(path, "app/"))
	from := moduleName(dir)
	if target == "" || target == from || slices.Contains(foundationModules, target) || dir == "bootstrap" || dir == "commands" {
		return ""
	}
	if from == "" || slices.Contains(foundationModules, from) {
		return dir + " imports feature module " + target + "; only bootstrap, commands and other feature modules may"
	}
	if !regexp.MustCompile(`\b` + target + `\b`).MatchString(docs[from]) {
		return dir + " imports feature module " + target + "; name it in the package comment of modules/" + from
	}
	return ""
}

// moduleName returns the module a directory such as modules/orders belongs to.
func moduleName(dir string) string {
	rest, ok := strings.CutPrefix(dir, "modules/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}
