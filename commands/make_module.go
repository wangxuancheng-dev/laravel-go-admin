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
	pkg, err := scaffoldModule(m.name)
	if err != nil {
		return err
	}

	c.Info(fmt.Sprintf("Created modules/%s and resources/js/pages/admin/%s/Index.tsx", pkg, pkg))
	if changed, err := editBootstrap(".", func(src string) (string, error) {
		return addModule(src, pkg)
	}); err != nil {
		return fmt.Errorf("scaffold ok, but registering in bootstrap/app.go failed: %w", err)
	} else if changed {
		c.Info("Registered in bootstrap/app.go")
	} else {
		c.Info("Already registered in bootstrap/app.go")
	}
	c.Info("Add UI strings in resources/js/lib/locales/ (see catalog.ts), then: go run . migrate")
	return nil
}

// scaffoldModule writes modules/<pkg> and its Inertia page under the working
// directory and returns the package name.
func scaffoldModule(rawName string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(rawName))
	if !isModuleSlug(name) {
		return "", fmt.Errorf("name must be a lowercase slug like notes or team-notes")
	}
	pkg := strings.ReplaceAll(name, "-", "")
	title := titleCaseSlug(name)
	singular := strings.TrimSuffix(pkg, "s")
	if singular == pkg {
		singular = pkg + "Item"
	}
	typeName := exportIdent(singular)
	dir := filepath.Join("modules", pkg)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("modules/%s already exists", pkg)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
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
		"Param":      "{" + pkg + "}",
		"Permission": pkg,
		"Page":       "admin/" + pkg + "/Index",
	}

	files := map[string]string{
		"module.go":     moduleTpl,
		"actions.go":    actionsTpl,
		"handlers.go":   handlersTpl,
		"api.go":        apiTpl,
		"migrations.go": migrationsTpl,
		pkg + ".go":     modelTpl,
	}
	for file, body := range files {
		if err := writeTemplate(filepath.Join(dir, file), body, data); err != nil {
			return "", err
		}
	}

	pageDir := filepath.Join("resources", "js", "pages", "admin", pkg)
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return "", err
	}
	return pkg, writeTemplate(filepath.Join(pageDir, "Index.tsx"), pageTpl, data)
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
	"app/internal/features"
	"app/internal/module"
)

// Feature is the plan entitlement that turns the module on for a tenant.
const Feature = "{{.Name}}"

// Limit caps how many records a tenant's plan allows; create enforces it. A
// per-period cap (calls a day, orders a month) counts that period in Used and
// says so in Name. Drop it if the module needs no limit.
const Limit = "{{.Name}}_records"

var Module = module.Module{
	Name:     "{{.Name}}",
	Features: []module.Feature{{"{{"}}Slug: Feature, Name: "{{.Title}}", Tiers: []string{"free", "pro", "enterprise"}}},
	Limits: []module.Limit{
		{Slug: Limit, Name: "{{.Title}} records", Tiers: map[string]int{"free": 100, "pro": 10_000}, Used: count},
	},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "{{.Permission}}.view", Name: "View {{.Title}}", Group: "{{.Title}}", Roles: []string{"editor"}},
			{Slug: "{{.Permission}}.manage", Name: "Manage {{.Title}}", Group: "{{.Title}}", Roles: []string{"editor"}},
		},
		Menus: []module.MenuItem{
			{Title: "{{.Title}}", Href: "{{.RouteBase}}", Icon: "Layers", Permission: "{{.Permission}}.view", Feature: Feature, Section: "Content", Order: 250},
		},
		Migrations: []db.Migration{
			{Name: "{{.Migration}}", Run: create{{.Type}}Table},
		},
		Routes: routes,
		API:    apiRoutes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(webRoutes)
}

func webRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "{{.Permission}}.view"}).
		Get("{{.RouteBase}}", Index).Name("{{.Package}}.index")
	route.Middleware(authz.Permission{Slug: "{{.Permission}}.manage"}).Group(func(route *routing.Router) {
		route.Post("{{.RouteBase}}", Store).Name("{{.Package}}.store")
		route.Put("{{.RouteBase}}/{{.Param}}", Update).Name("{{.Package}}.update")
		route.Delete("{{.RouteBase}}/{{.Param}}", Destroy).Name("{{.Package}}.destroy")
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(featureAPIRoutes)
}

func featureAPIRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "{{.Permission}}.view"}).Group(func(route *routing.Router) {
		route.Get("{{.RouteBase}}", APIIndex)
		route.Get("{{.RouteBase}}/{{.Param}}", APIShow)
	})
	route.Middleware(authz.Permission{Slug: "{{.Permission}}.manage"}).Group(func(route *routing.Router) {
		route.Post("{{.RouteBase}}", APIStore)
		route.Put("{{.RouteBase}}/{{.Param}}", APIUpdate)
		route.Delete("{{.RouteBase}}/{{.Param}}", APIDestroy)
	})
}
`

const actionsTpl = `package {{.Package}}

import (
	"context"
	"errors"

	"go.laravel.com/model"

	"app/internal/quota"
)

// The web and API handlers both go through these, so a side effect added here
// reaches every entry point.

var errLimit = errors.New("the plan's {{.Title}} limit is reached")

func create(ctx context.Context, form *Form) ({{.Type}}, error) {
	used, err := count(ctx)
	if err != nil {
		return {{.Type}}{}, err
	}
	if quota.Reached(ctx, Limit, used) {
		return {{.Type}}{}, errLimit
	}
	row := {{.Type}}{Title: form.Title}
	return row, model.Create(ctx, &row)
}

// count is what the tenant uses of Limit.
func count(ctx context.Context) (int64, error) {
	n, err := model.Query[{{.Type}}]().Count(ctx)
	return int64(n), err
}

func update(ctx context.Context, row *{{.Type}}, form *Form) error {
	row.Title = form.Title
	return model.Save(ctx, row)
}

func destroy(ctx context.Context, row *{{.Type}}) error {
	return model.Delete(ctx, row)
}
`

const handlersTpl = `package {{.Package}}

import (
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/queryutil"
)

type IndexQuery struct {
	Q string ` + "`" + `json:"q"` + "`" + `
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Q, rule.Max(100)))
}

type Form struct {
	Title string ` + "`" + `json:"title"` + "`" + `
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Title, rule.Required, rule.Max(200)))
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query := model.Query[{{.Type}}]().OrderByDesc("id")
	if term := strings.TrimSpace(q.Q); term != "" {
		query = query.WhereLike("title", queryutil.EscapeLike(term)+"%", false)
	}
	rows, err := query.Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("{{.Page}}", inertia.Props{
		"items": rows.WithQueryString(),
		"q":     q.Q,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := create(r, &form); errors.Is(err, errLimit) {
		return i18n.Invalid(r, "title", "Your plan's limit is reached. Upgrade to add more.")
	} else if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", ":name created.", "name", "{{.Title}}")
	return web.RedirectRoute("{{.Package}}.index")
}

func Update(r *web.Request) *web.Response {
	row, err := model.FromRoute[{{.Type}}](r, "{{.Package}}")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := update(r, &row, &form); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", ":name updated.", "name", "{{.Title}}")
	return web.RedirectRoute("{{.Package}}.index")
}

func Destroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[{{.Type}}](r, "{{.Package}}")
	if err != nil {
		return web.Fail(err)
	}
	if err := destroy(r, &row); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", ":name deleted.", "name", "{{.Title}}")
	return web.RedirectRoute("{{.Package}}.index")
}
`

const apiTpl = `package {{.Package}}

import (
	"errors"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/i18n"
)

func APIIndex(r *web.Request) *web.Response {
	rows, err := model.Query[{{.Type}}]().OrderByDesc("id").CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows.WithQueryString())
}

func APIShow(r *web.Request) *web.Response {
	row, err := model.FromRoute[{{.Type}}](r, "{{.Package}}")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(row)
}

func APIStore(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	row, err := create(r, &form)
	if errors.Is(err, errLimit) {
		return i18n.Invalid(r, "title", "Your plan's limit is reached. Upgrade to add more.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(row)
}

func APIUpdate(r *web.Request) *web.Response {
	row, err := model.FromRoute[{{.Type}}](r, "{{.Package}}")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := update(r, &row, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(row)
}

func APIDestroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[{{.Type}}](r, "{{.Package}}")
	if err != nil {
		return web.Fail(err)
	}
	if err := destroy(r, &row); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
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

func ({{.Type}}) TableName() string { return "{{.Table}}" }
`

const pageTpl = `import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import type { FormEvent } from 'react';
import { useMemo } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { TextField } from '@/components/form-fields';
import { ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type Item = { id: number; title: string; updated_at: string };

const column = createColumnHelper<Item>();

export default function Index({
    items,
    q = '',
}: {
    items: Paginator<Item>;
    q?: string;
}) {
    const t = useT();
    const confirm = useConfirm();
    const can = useCan();
    const canManage = can('{{.Permission}}.manage');
    const form = useForm({ title: '' });
    const list = useListQuery('/admin{{.RouteBase}}', { q });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/admin{{.RouteBase}}', { onSuccess: () => form.reset() });
    }

    const columns = useMemo(
        () => [
            column.accessor('id', { header: t('ID') }),
            column.accessor('title', { header: t('Title') }),
            column.display({
                id: 'actions',
                header: '',
                cell: ({ row }) =>
                    canManage ? (
                        <Button
                            size="sm"
                            variant="outline"
                            onClick={async () => {
                                const ok = await confirm({
                                    title: t('Delete "{name}"?', { name: row.original.title }),
                                    confirmLabel: t('Delete'),
                                    destructive: true,
                                });
                                if (ok) router.delete(` + "`" + `/admin{{.RouteBase}}/${row.original.id}` + "`" + `);
                            }}
                        >
                            {t('Delete')}
                        </Button>
                    ) : null,
            }),
        ],
        [canManage, confirm, t],
    );

    return (
        <Page title={t('{{.Title}}')}>
            <div className="space-y-4">
                {canManage ? (
                    <form className="flex flex-wrap items-end gap-3" onSubmit={submit}>
                        <TextField
                            id="title"
                            label={t('Title')}
                            value={form.data.title}
                            onChange={(e) => form.setData('title', e.target.value)}
                            error={form.errors.title}
                            className="w-64"
                        />
                        <Button disabled={form.processing}>{t('Create')}</Button>
                    </form>
                ) : null}
                <ListFilters list={list} search="q" searchPlaceholder={t('Name starts with…')} />
                <DataTable
                    columns={columns}
                    data={items.data}
                    empty={listEmptyMessage(t, list, { empty: t('No results.') })}
                />
                <Pagination paginator={items} />
            </div>
        </Page>
    );
}
`
