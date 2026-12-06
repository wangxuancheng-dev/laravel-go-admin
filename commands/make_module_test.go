package commands

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScaffoldModuleWritesParseableFiles(t *testing.T) {
	t.Chdir(t.TempDir())

	pkg, err := scaffoldModule("team-notes")
	if err != nil {
		t.Fatal(err)
	}
	if pkg != "teamnotes" {
		t.Fatalf("package = %q", pkg)
	}

	dir := filepath.Join("modules", pkg)
	for _, file := range []string{"module.go", "actions.go", "handlers.go", "api.go", "migrations.go", "teamnotes.go"} {
		if _, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, file), nil, parser.AllErrors); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}

	module := read(t, filepath.Join(dir, "module.go"))
	for _, want := range []string{"API:    apiRoutes", `"/teamnotes/{teamnotes}"`, "APIUpdate"} {
		if !strings.Contains(module, want) {
			t.Errorf("module.go lacks %s", want)
		}
	}
	if actions := read(t, filepath.Join(dir, "actions.go")); !strings.Contains(actions, "quota.Reached(ctx, Limit, used)") {
		t.Error("create does not enforce the plan limit")
	}
	if model := read(t, filepath.Join(dir, "teamnotes.go")); !strings.Contains(model, `return "teamnotes"`) {
		t.Error("model does not pin the migration's table name")
	}
	if _, err := os.Stat(filepath.Join("resources", "js", "pages", "admin", pkg, "Index.tsx")); err != nil {
		t.Error(err)
	}
}

func TestScaffoldModuleRefusesExistingModule(t *testing.T) {
	t.Chdir(t.TempDir())

	if _, err := scaffoldModule("notes"); err != nil {
		t.Fatal(err)
	}
	if _, err := scaffoldModule("notes"); err == nil {
		t.Fatal("expected an error for an existing module")
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
