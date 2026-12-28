package commands

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const everyKind = "name:string:名称,remark:text,quantity:int:数量,price:decimal,active:bool,bought_on:date,type:enum(it=设备|office):类型"

// The templates are text, so only building and running what they make shows
// they still fit the app. An overlay adds the module without writing it here.
func TestScaffoldedModuleBuildsAndPassesItsTests(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the app")
	}
	root := chdirScaffold(t)
	if _, err := scaffoldModule("team-assets", "团队资产", everyKind); err != nil {
		t.Fatal(err)
	}
	if _, err := editBootstrap(".", func(src string) (string, error) { return addModule(src, "teamassets") }); err != nil {
		t.Fatal(err)
	}

	// AssertInertia looks for the page on disk, where an overlay can't put it.
	test := filepath.Join("tests", "feature", "teamassets_test.go")
	src := read(t, test)
	for _, page := range []string{"Index", "Form"} {
		if _, err := os.Stat(filepath.Join("resources", "js", "pages", "admin", "teamassets", page+".tsx")); err != nil {
			t.Error(err)
		}
		src = strings.ReplaceAll(src, `.AssertInertia("admin/teamassets/`+page+`")`, "")
	}
	if err := os.WriteFile(test, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{}
	err = filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err == nil && (strings.HasSuffix(path, ".go") || path == openAPIFile) {
			replace[filepath.Join(root, path)] = filepath.Join(here, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("overlay.json", overlay, 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "test", "-v", "-vet=off", "-overlay", filepath.Join(here, "overlay.json"), "-run", "^(TestTeamasset.*|TestOpenAPIMatchesTheAPI)$", "./tests/feature")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil || strings.Count(string(out), "--- PASS: Test") != 4 {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestScaffoldTranslatesWhatItIsGivenAndListsTheRest(t *testing.T) {
	chdirScaffold(t)
	made, err := scaffoldModule("team-assets", "", everyKind)
	if err != nil {
		t.Fatal(err)
	}

	var page, server map[string]any
	for path, into := range map[string]*map[string]any{"modules/teamassets/zh.json": &page, "lang/zh.json": &server} {
		if err := json.Unmarshal([]byte(read(t, path)), into); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	if page["Quantity"] != "数量" || page["it"] != "设备" {
		t.Errorf("page copy = %v", page)
	}
	if _, ok := page["Name"]; ok {
		t.Error("the module repeats copy the app already translates")
	}
	if server["quantity"] != "数量" || server[":name created."] == nil {
		t.Error("lang/zh.json lacks the field's label or lost what it had")
	}
	left := strings.Join(made.untranslated, "; ")
	for _, want := range []string{`"Team Assets" in modules/teamassets/zh.json`, `"bought on" in lang/zh.json`} {
		if !strings.Contains(left, want) {
			t.Errorf("%s isn't listed as untranslated: %s", want, left)
		}
	}
}

func TestScaffoldRefusesBadInput(t *testing.T) {
	chdirScaffold(t)
	for _, fields := range []string{
		"", "title", "Title:string", "title:money", "id:string", "amount:int", "title:string,title:text",
		"title:string,status:enum", "title:string,status:enum(In Progress)", "title:string(a|b)",
	} {
		if _, err := scaffoldModule("notes", "", fields); err == nil {
			t.Errorf("fields %q accepted", fields)
		}
	}
	for _, name := range []string{"", "3d", "type", "Team Notes", "../x"} {
		if _, err := scaffoldModule(name, "", defaultModuleFields); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
	if _, err := scaffoldModule("tasks", "", defaultModuleFields); err == nil {
		t.Error("a module took names the API document already has")
	}
	if _, err := scaffoldModule("notes", "", defaultModuleFields); err != nil {
		t.Fatal(err)
	}
	if _, err := scaffoldModule("notes", "", defaultModuleFields); err == nil {
		t.Error("an existing module was overwritten")
	}
}

// chdirScaffold moves to a temporary directory with the files the scaffold
// edits, and returns the app's root.
func chdirScaffold(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, path := range []string{"bootstrap/app.go", "lang/zh.json", "resources/js/lib/locales/zh.json", "handlers/openapi/openapi.yaml"} {
		to := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, []byte(read(t, filepath.Join(root, path))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return root
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
