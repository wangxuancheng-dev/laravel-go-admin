package commands

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"time"
	"unicode"

	"go.laravel.com/console"
)

//go:embed stubs/module
var moduleStubs embed.FS

// MakeModule scaffolds a tenant console module under modules/<name>.
type MakeModule struct {
	name   string
	fields string
	zh     string
}

func (*MakeModule) Name() string { return "make:module" }
func (*MakeModule) Description() string {
	return "Scaffold a tenant module (list, form, CSV, documented API, migration, translations, feature test)"
}

func (m *MakeModule) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.name, "name", "", "Module `name` (lowercase slug, e.g. notes)")
	flags.StringVar(&m.fields, "fields", defaultModuleFields,
		"Comma-separated `fields`, name:type[:中文]; types: "+strings.Join(fieldKinds, ", ")+" (an enum as status:enum(open|done))")
	flags.StringVar(&m.zh, "zh", "", "The module's Chinese `title`")
}

func (m *MakeModule) Run(ctx context.Context, c *console.Console) error {
	var err error
	if m.name == "" {
		if m.name, err = c.Ask(ctx, "Module name (lowercase slug)", console.Required()); err != nil {
			return err
		}
	}
	made, err := scaffoldModule(m.name, m.zh, m.fields)
	if err != nil {
		return err
	}

	for _, file := range made.files {
		c.Info("Created " + filepath.ToSlash(file))
	}
	c.Info("Documented its API in " + filepath.ToSlash(openAPIFile))
	if changed, err := editBootstrap(".", func(src string) (string, error) {
		return addModule(src, made.pkg)
	}); err != nil {
		return fmt.Errorf("scaffold ok, but registering in bootstrap/app.go failed: %w", err)
	} else if changed {
		c.Info("Registered in bootstrap/app.go")
	} else {
		c.Info("Already registered in bootstrap/app.go")
	}
	if len(made.untranslated) > 0 {
		c.Warn("Still to translate: " + strings.Join(made.untranslated, "; "))
	}
	c.Info("Next: npm run check:fix, then go run . migrate and go test ./tests/...")
	return nil
}

type scaffolded struct {
	pkg          string
	files        []string
	untranslated []string // copy left without a Chinese translation
}

// moduleStub is what the templates in stubs/module read.
type moduleStub struct {
	Package, Name, Title, Type, Migration string
	Fields                                []moduleField
}

func (s moduleStub) Param() string       { return "{" + s.Package + "}" }
func (s moduleStub) LowerType() string   { return strings.ToLower(s.Type[:1]) + s.Type[1:] }
func (s moduleStub) First() moduleField  { return s.Fields[0] }
func (s moduleStub) Rest() []moduleField { return s.Fields[1:] }

// Filters are the fields the list filters by, besides its search.
func (s moduleStub) Filters() []moduleField {
	return slices.DeleteFunc(slices.Clone(s.Fields), func(f moduleField) bool { return f.Kind != "enum" && f.Kind != "bool" })
}

func (s moduleStub) Has(kind string) bool {
	return slices.ContainsFunc(s.Fields, func(f moduleField) bool { return f.Kind == kind })
}

// FormImports are the form-fields components the form page uses.
func (s moduleStub) FormImports() string {
	names := []string{"TextField"}
	for kind, name := range map[string]string{"date": "DateField", "enum": "SelectField", "bool": "SwitchField", "text": "TextareaField"} {
		if s.Has(kind) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// scaffoldModule writes the module, its pages, translations and feature test
// under the working directory.
func scaffoldModule(rawName, zh, fieldSpec string) (scaffolded, error) {
	fields, err := parseFields(fieldSpec)
	if err != nil {
		return scaffolded{}, err
	}
	name := strings.ToLower(strings.TrimSpace(rawName))
	pkg := strings.ReplaceAll(name, "-", "")
	if !isModuleSlug(name) || !token.IsIdentifier(pkg) {
		return scaffolded{}, fmt.Errorf("name must be a lowercase slug like notes or team-notes")
	}
	singular := strings.TrimSuffix(pkg, "s")
	if singular == pkg {
		singular = pkg + "Item"
	}
	data := moduleStub{
		Package:   pkg,
		Name:      name,
		Title:     titleCaseSlug(name),
		Type:      exportIdent(singular),
		Migration: time.Now().UTC().Format("2006_01_02_150405") + "_create_" + pkg + "_table",
		Fields:    fields,
	}

	dir := filepath.Join("modules", pkg)
	pageDir := filepath.Join("resources", "js", "pages", "admin", pkg)
	test := filepath.Join("tests", "feature", pkg+"_test.go")
	for _, path := range []string{dir, pageDir, test} {
		if _, err := os.Stat(path); err == nil {
			return scaffolded{}, fmt.Errorf("%s already exists", filepath.ToSlash(path))
		} else if !os.IsNotExist(err) {
			return scaffolded{}, err
		}
	}

	documented, err := documentModule(data)
	if err != nil {
		return scaffolded{}, err
	}

	made := scaffolded{pkg: pkg}
	for _, file := range []struct{ stub, path string }{
		{"module.go", filepath.Join(dir, "module.go")},
		{"actions.go", filepath.Join(dir, "actions.go")},
		{"handlers.go", filepath.Join(dir, "handlers.go")},
		{"filter.go", filepath.Join(dir, "filter.go")},
		{"api.go", filepath.Join(dir, "api.go")},
		{"migrations.go", filepath.Join(dir, "migrations.go")},
		{"model.go", filepath.Join(dir, pkg+".go")},
		{"feature_test.go", test},
		{"Index.tsx", filepath.Join(pageDir, "Index.tsx")},
		{"Form.tsx", filepath.Join(pageDir, "Form.tsx")},
	} {
		if err := writeStub(file.stub, file.path, data); err != nil {
			return made, err
		}
		made.files = append(made.files, file.path)
	}
	if err := os.WriteFile(openAPIFile, documented, 0o644); err != nil {
		return made, err
	}
	err = made.translate(data, zh)
	return made, err
}

var openAPIFile = filepath.Join("handlers", "openapi", "openapi.yaml")

// documentModule returns the OpenAPI document with the module's operations
// and schemas added.
func documentModule(data moduleStub) ([]byte, error) {
	src, err := os.ReadFile(openAPIFile)
	if err != nil {
		return nil, err
	}
	doc := string(src)
	for _, taken := range []string{"    /" + data.Package, "        " + data.Type, "        " + data.Type + "Page", "        " + data.Type + "Input"} {
		if strings.Contains(doc, "\n"+taken+":") {
			return nil, fmt.Errorf("%s already documents %s", filepath.ToSlash(openAPIFile), strings.TrimSpace(taken))
		}
	}
	for _, part := range []struct{ stub, before string }{
		{"openapi_paths.yaml", "\ncomponents:"},
		{"openapi_schemas.yaml", "\n    securitySchemes:"},
	} {
		added, err := renderStub(part.stub, data)
		if err != nil {
			return nil, err
		}
		at := strings.Index(doc, part.before)
		if at < 0 {
			return nil, fmt.Errorf("%s has no %q line", filepath.ToSlash(openAPIFile), strings.TrimSpace(part.before))
		}
		doc = doc[:at+1] + string(added) + doc[at+1:]
	}
	return []byte(doc), nil
}

// translate writes the module's Chinese: page copy beside its Go code and
// field names for validation messages in lang/zh.json. It skips what the app
// already translates.
func (made *scaffolded) translate(data moduleStub, zh string) error {
	page := []moduleOption{{data.Title, zh}, {"View " + data.Title, ""}, {"Manage " + data.Title, ""}, {data.Title + " records", ""}}
	if zh != "" {
		page[1].Zh, page[2].Zh, page[3].Zh = "查看"+zh, "管理"+zh, zh+"记录数"
	}
	var labels []moduleOption
	for _, f := range data.Fields {
		page = append(append(page, moduleOption{f.Label(), f.Zh}), f.Options...)
		labels = append(labels, moduleOption{strings.ReplaceAll(f.Name, "_", " "), f.Zh})
	}

	file := filepath.Join("modules", data.Package, "zh.json")
	shared := filepath.Join("resources", "js", "lib", "locales", "zh.json")
	lines, err := made.missing(shared, file, page)
	if err != nil {
		return err
	}
	if len(lines) > 0 {
		if err := os.WriteFile(file, []byte("{\n"+strings.Join(lines, ",\n")+"\n}\n"), 0o644); err != nil {
			return err
		}
		made.files = append(made.files, file)
	}

	server := filepath.Join("lang", "zh.json")
	lines, err = made.missing(server, server, labels)
	if err != nil || len(lines) == 0 {
		return err
	}
	src, err := os.ReadFile(server)
	if err != nil {
		return err
	}
	body := strings.TrimRight(strings.TrimSuffix(strings.TrimSpace(string(src)), "}"), " \r\n")
	return os.WriteFile(server, []byte(body+",\n"+strings.Join(lines, ",\n")+"\n}\n"), 0o644)
}

// missing returns JSON lines for the texts the catalog lacks, and notes the
// ones that came without Chinese, which belong in dest.
func (made *scaffolded) missing(catalog, dest string, texts []moduleOption) ([]string, error) {
	src, err := os.ReadFile(catalog)
	if err != nil {
		return nil, err
	}
	known := map[string]any{}
	if err := json.Unmarshal(src, &known); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.ToSlash(catalog), err)
	}
	var lines []string
	for _, text := range texts {
		if _, ok := known[text.Value]; ok {
			continue
		}
		known[text.Value] = text.Zh
		if text.Zh == "" {
			made.untranslated = append(made.untranslated, fmt.Sprintf("%q in %s", text.Value, filepath.ToSlash(dest)))
			continue
		}
		key, _ := json.Marshal(text.Value)
		value, _ := json.Marshal(text.Zh)
		lines = append(lines, "    "+string(key)+": "+string(value))
	}
	return lines, nil
}

func isModuleSlug(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if unicode.IsLower(r) || unicode.IsDigit(r) {
			continue
		}
		if r == '-' && i > 0 && i < len(s)-1 {
			continue
		}
		return false
	}
	return true
}

func titleCaseSlug(s string) string {
	parts := strings.Split(s, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

func exportIdent(s string) string {
	s = strings.ReplaceAll(s, "-", "")
	if s == "" {
		return "Item"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func renderStub(stub string, data moduleStub) ([]byte, error) {
	tpl, err := template.ParseFS(moduleStubs, "stubs/module/"+stub+".tmpl")
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = tpl.Execute(&out, data)
	return out.Bytes(), err
}

func writeStub(stub, path string, data moduleStub) error {
	src, err := renderStub(stub, data)
	if err != nil {
		return err
	}
	if strings.HasSuffix(path, ".go") {
		if src, err = format.Source(src); err != nil {
			return fmt.Errorf("%s: %w", stub, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, src, 0o644)
}
