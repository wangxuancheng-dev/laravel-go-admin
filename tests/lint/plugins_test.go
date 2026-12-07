package lint_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A plugin (docs/plugins.md) is removed by deleting its directories and its
// line in bootstrap/app.go, so nothing else may name it: only modules/<name>
// imports plugins/<name>, and only bootstrap imports modules/<name>. Tests
// count too, since they'd stop compiling.
func TestOnlyAPluginsOwnModuleReachesIt(t *testing.T) {
	root := moduleRoot(t)
	imports := map[string][]string{} // package dir -> import paths, every file included
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == "plugins" || d.Name() == "node_modules" || d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(rel)
		for _, imp := range file.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			imports[dir] = append(imports[dir], p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// A plugin's module is the one directory that imports its package.
	pluginModules := map[string]bool{}
	var issues []string
	for dir, paths := range imports {
		for _, p := range paths {
			name, ok := pluginName(p)
			if !ok {
				continue
			}
			if dir != "modules/"+name {
				issues = append(issues, dir+" imports "+p+"; only modules/"+name+" may")
				continue
			}
			pluginModules["app/modules/"+name] = true
		}
	}
	for dir, paths := range imports {
		for _, p := range paths {
			if pluginModules[p] && dir != "bootstrap" && "app/"+dir != p {
				issues = append(issues, dir+" imports "+p+"; only bootstrap may")
			}
		}
	}
	slices.Sort(issues)
	for _, issue := range slices.Compact(issues) {
		t.Error(issue)
	}
}

// pluginName returns the plugin an import path belongs to, such as feishu
// for plugins/feishu/smtptest.
func pluginName(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, "plugins/")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "/")
	return name, true
}
