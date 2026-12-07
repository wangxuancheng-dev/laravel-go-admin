package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bootstrapSource = `package bootstrap

import (
	"app/internal/module"
	"app/modules/core"
	"app/modules/feishu"
)

func init() {
	module.Register(
		core.Module,
		feishu.Module,
	)
}
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pluginApp is a project root with a plugin's module and package in place.
func pluginApp(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	writeFile(t, "go.mod", "module app\n\ngo 1.27\n")
	writeFile(t, "bootstrap/app.go", bootstrapSource)
	writeFile(t, "modules/wecom/module.go", "package wecom\n")
	writeFile(t, "plugins/wecom/go.mod", "module plugins/wecom\n\ngo 1.27\n")
}

func TestPluginInstallRegistersTheModuleAndGoMod(t *testing.T) {
	pluginApp(t)

	notes, err := installPlugin(t.Context(), ".", "wecom", "")
	if err != nil {
		t.Fatalf("%v (%v)", err, notes)
	}

	app := read(t, "bootstrap/app.go")
	for _, want := range []string{"\t\"app/modules/wecom\"\n", "\t\tfeishu.Module,\n\t\twecom.Module,\n\t)"} {
		if !strings.Contains(app, want) {
			t.Errorf("bootstrap lacks %q:\n%s", want, app)
		}
	}
	mod := read(t, "go.mod")
	if !strings.Contains(mod, "plugins/wecom v0.0.0") || !strings.Contains(mod, "replace plugins/wecom => ./plugins/wecom") {
		t.Errorf("go.mod = %s", mod)
	}

	if _, err := installPlugin(t.Context(), ".", "wecom", ""); err != nil {
		t.Fatal(err)
	}
	if again := read(t, "bootstrap/app.go"); again != app || strings.Count(again, "wecom.Module") != 1 {
		t.Errorf("installing twice changed bootstrap:\n%s", again)
	}
}

func TestPluginInstallNeedsTheAppModule(t *testing.T) {
	pluginApp(t)

	if _, err := installPlugin(t.Context(), ".", "missing", ""); err == nil || !strings.Contains(err.Error(), "modules/missing/module.go") {
		t.Fatalf("err = %v", err)
	}
	if _, err := installPlugin(t.Context(), ".", "../etc", ""); err == nil {
		t.Fatal("a path is not a plugin name")
	}
	if read(t, "bootstrap/app.go") != bootstrapSource {
		t.Error("a refused install changed bootstrap")
	}
}

func TestPluginInstallCanRequireAPublishedPackage(t *testing.T) {
	pluginApp(t)
	if err := os.RemoveAll("plugins"); err != nil {
		t.Fatal(err)
	}

	if _, err := installPlugin(t.Context(), ".", "wecom", "example.com/acme/wecom@v1.2.0"); err != nil {
		t.Fatal(err)
	}

	if mod := read(t, "go.mod"); !strings.Contains(mod, "example.com/acme/wecom v1.2.0") || strings.Contains(mod, "replace") {
		t.Errorf("go.mod = %s", mod)
	}
}

func TestPluginRemoveUndoesInstallAndPurgeDeletesTheDirectories(t *testing.T) {
	pluginApp(t)
	if _, err := installPlugin(t.Context(), ".", "wecom", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := removePlugin(t.Context(), ".", "wecom", false); err != nil {
		t.Fatal(err)
	}

	if read(t, "bootstrap/app.go") != bootstrapSource {
		t.Errorf("bootstrap = %s", read(t, "bootstrap/app.go"))
	}
	if mod := read(t, "go.mod"); strings.Contains(mod, "plugins/wecom") {
		t.Errorf("go.mod = %s", mod)
	}
	if !fileExists("modules/wecom") || !fileExists("plugins/wecom") {
		t.Fatal("removing without -purge deleted directories")
	}

	if _, err := removePlugin(t.Context(), ".", "wecom", true); err != nil {
		t.Fatal(err)
	}
	if fileExists("modules/wecom") || fileExists("plugins/wecom") {
		t.Error("-purge left directories behind")
	}
}
