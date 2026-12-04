package commands

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"
	"unicode"

	"go.laravel.com/console"
)

// MakeModule scaffolds a tenant console sample module under modules/<name>.
type MakeModule struct {
	name string
}

func (*MakeModule) Name() string { return "make:module" }
func (*MakeModule) Description() string {
	return "Scaffold a tenant module (handlers, migration, model, Inertia stub)"
}

func (m *MakeModule) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.name, "name", "", "Module `name` (lowercase slug, e.g. notes)")
}

func (m *MakeModule) Run(ctx context.Context, c *console.Console) error {
	var err error
	if m.name == "" {
		if m.name, err = c.Ask(ctx, "Module name (lowercase slug)", console.Required()); err != nil {
			return err
		}
	}
	name := strings.ToLower(strings.TrimSpace(m.name))
	if !isModuleSlug(name) {
		return fmt.Errorf("name must be a lowercase slug like notes or team-notes")
	}
	pkg := strings.ReplaceAll(name, "-", "")
	if pkg == "" {
		return fmt.Errorf("invalid module name")
	}
	title := titleCaseSlug(name)
	singular := strings.TrimSuffix(pkg, "s")
	if singular == pkg {
		singular = pkg + "Item"
	}
	typeName := exportIdent(singular)
	dir := filepath.Join("modules", pkg)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("modules/%s already exists", pkg)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	stamp := time.Now().UTC().Format("2006_01_02_150405")
	data := map[string]string{
		"Package":    pkg,
		"Name":       name,
		"Title":      title,
		"Type":       typeName,
		"Table":      pkg,
		"Migration":  stamp + "_create_" + pkg + "_table",
		"RouteBase":  "/" + pkg,
		"Permission": pkg,
		"Page":       "admin/" + pkg + "/Index",
	}

	files := map[string]string{
		"module.go":     moduleTpl,
		"handlers.go":   handlersTpl,
		"migrations.go": migrationsTpl,
		pkg + ".go":     modelTpl,
	}
	for name, body := range files {
		if err := writeTemplate(filepath.Join(dir, name), body, data); err != nil {
			return err
		}
	}

	pageDir := filepath.Join("resources", "js", "pages", "admin", pkg)
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return err
	}
	if err := writeTemplate(filepath.Join(pageDir, "Index.tsx"), pageTpl, data); err != nil {
		return err
	}

	c.Info(fmt.Sprintf("Created modules/%s and resources/js/pages/admin/%s/Index.tsx", pkg, pkg))
	c.Info("Register it in bootstrap/app.go:")
	c.Line(fmt.Sprintf("  module.Register(..., %s.Module)", pkg))
	c.Info(fmt.Sprintf(`  import "app/modules/%s"`, pkg))
	c.Info("Then run: go run . migrate")
	return nil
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

func writeTemplate(path, body string, data map[string]string) error {
	tpl, err := template.New(path).Parse(body)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return tpl.Execute(f, data)
}

const moduleTpl = `package {{.Package}}

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
)

var Module = module.Module{
	Name: "{{.Name}}",
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "{{.Permission}}.view", Name: "View {{.Title}}", Group: "{{.Title}}", Roles: []string{"editor"}},
			{Slug: "{{.Permission}}.manage", Name: "Manage {{.Title}}", Group: "{{.Title}}"},
		},
		Menus: []module.MenuItem{
			{Title: "{{.Title}}", Href: "{{.RouteBase}}", Icon: "Layers", Permission: "{{.Permission}}.view", Section: "Content", Order: 250},
		},
		Migrations: []db.Migration{
			{Name: "{{.Migration}}", Run: create{{.Type}}Table},
		},
		Routes: routes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "{{.Permission}}.view"}).
		Get("{{.RouteBase}}", Index).Name("{{.Package}}.index")
	route.Middleware(authz.Permission{Slug: "{{.Permission}}.manage"}).Group(func(route *routing.Router) {
		route.Post("{{.RouteBase}}", Store).Name("{{.Package}}.store")
		route.Delete("{{.RouteBase}}/{{{.Package}}}", Destroy).Name("{{.Package}}.destroy")
	})
}
`

const handlersTpl = `package {{.Package}}

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type Form struct {
	Title string ` + "`" + `json:"title"` + "`" + `
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Title, rule.Required, rule.Max(200)))
}

func Index(r *web.Request) *web.Response {
	rows, err := model.Query[{{.Type}}]().OrderByDesc("id").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("{{.Page}}", inertia.Props{"items": rows.WithQueryString()})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	row := {{.Type}}{Title: form.Title}
	if err := model.Create(r, &row); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "{{.Title}} created.")
	return web.RedirectRoute("{{.Package}}.index")
}

func Destroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[{{.Type}}](r, "{{.Package}}")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &row); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "{{.Title}} deleted.")
	return web.RedirectRoute("{{.Package}}.index")
}
`

const migrationsTpl = `package {{.Package}}

import (
	"context"

	"go.laravel.com/schema"
)

func create{{.Type}}Table(ctx context.Context) error {
	return schema.Create(ctx, "{{.Table}}", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.Timestamps()
	})
}
`

const modelTpl = `package {{.Package}}

import "time"

type {{.Type}} struct {
	ID        int64     ` + "`" + `json:"id"` + "`" + `
	Title     string    ` + "`" + `json:"title"` + "`" + `
	CreatedAt time.Time ` + "`" + `json:"created_at"` + "`" + `
	UpdatedAt time.Time ` + "`" + `json:"updated_at"` + "`" + `
}
`

const pageTpl = `import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Pagination } from '@/components/pagination';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import type { Paginator } from '@/types';

type Item = { id: number; title: string };

export default function Index({ items }: { items: Paginator<Item> }) {
    const t = useT();
    const form = useForm({ title: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('{{.RouteBase}}', { onSuccess: () => form.reset() });
    }

    return (
        <Page title={t('{{.Title}}')}>
            <div className="space-y-4">
                <form className="flex flex-wrap items-end gap-2" onSubmit={submit}>
                    <Input
                        value={form.data.title}
                        onChange={(e) => form.setData('title', e.target.value)}
                        placeholder={t('Title')}
                        className="w-64"
                    />
                    <Button disabled={form.processing}>{t('Create')}</Button>
                </form>
                <ul className="divide-y rounded-md border border-zinc-200 bg-white">
                    {items.data.length === 0 ? (
                        <li className="px-3 py-4 text-sm text-zinc-500">{t('No results.')}</li>
                    ) : (
                        items.data.map((item) => (
                            <li key={item.id} className="flex items-center justify-between gap-2 px-3 py-2 text-sm">
                                <span>{item.title}</span>
                                <Button size="sm" variant="outline" onClick={() => router.delete(` + "`" + `{{.RouteBase}}/${item.id}` + "`" + `)}>
                                    {t('Delete')}
                                </Button>
                            </li>
                        ))
                    )}
                </ul>
                <Pagination paginator={items} />
            </div>
        </Page>
    );
}
`
