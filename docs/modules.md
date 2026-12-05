# Modules

Feature packages plug into the consoles through an in-process registry (`internal/module`). Modules are compiled into the binary; there is no out-of-process plugin runtime.

## Layout

```text
internal/module/        Module type + registry
modules/
  core/                 foundation: dashboard; users, roles, logs, API, profile, notifications, webhooks
  articles/             sample business module (plan feature: articles)
  tasks/                second sample module (sortable list + bulk actions)
  media/                uploads, soft-delete, usage links from articles
  dictionaries/         code/value dictionaries + cached API by code
  settings/             foundation: workspace settings (KV: site name, support email, timezone)
  billing/              Stripe checkout / portal / “My plan”
  platform/             foundation: platform console (tenants, operations, entitlements)
```

## Declaring a module

A module is a value, not an interface. It declares what it adds to each console:

```go
var Module = module.Module{
	Name: "articles",
	Tenant: module.Console{
		Permissions: []module.Permission{{Slug: "articles.view", Name: "View articles", Group: "Articles", Roles: []string{"editor"}}},
		Menus:       []module.MenuItem{{Title: "Articles", Href: "/articles", Icon: "FileText", Permission: "articles.view"}},
		Migrations:  []db.Migration{{Name: "2026_12_03_093016_create_articles_table", Run: createArticlesTable}},
		Routes:      routes,
		API:         apiRoutes,
	},
	Demo: demo, // sample data for `db:seed` only
}
```

| Field | Used by |
|-------|---------|
| `Permissions` | `actions.SyncPermissions`: creates missing permissions on `db:seed` and on every tenant migration. A new permission goes to `admin` and the roles in `Roles`; existing grants are never touched again. |
| `Roles` | Default roles (besides `admin`) created by `SyncPermissions` for the console, such as `editor` or the platform `viewer`. A permission's `Roles` must name one of them. |
| `Menus` | Shared Inertia prop `menus`, filtered on the server by `Permission` and optional `Feature` (plan flag via `features.Enabled`). Optional `Section` (sidebar heading), `Group` (collapsible parent such as API / System), and `Account` (hide from sidebar; keep for palette / Profile). |
| `Migrations` | Merged into `migrations.Tenant()` / `migrations.All()`; `migrate` runs everything in name order. |
| `Routes` | Mounted inside the authenticated, operation-logged group of the console, behind `tenancy.RequireScope`. Guard each route with `authz.Permission`; for record-level rules, load the record through a check like `articles.owned` (authors change their own articles, `articles.manage` changes anyone's). Handlers shared by both consoles redirect with `tenancy.Path(r, "/users")` and pages link with `useBase()`. |
| `API` | This console's `/api/v1` routes, mounted after token auth, quota and metering, behind `tenancy.RequireScope`. Guard each route with `authz.Permission` (and `features.Require` for plan-gated modules); `routes/api.go` never imports a module. |
| `Module.SharedAPI` | `/api/v1` routes served in every console. API paths have no `/platform` prefix (the host picks the console), so a path both consoles need can be registered only once: put it here, not in both `Console.API`s. Core uses it for `/me`, tokens, users, roles, logs and usage. |
| `Demo` | Runs from the `database` seeder only, never when provisioning a tenant. |

## Adding a module

Scaffold a starter with:

```shell
go run . make:module --name=notes
```

That writes `modules/<name>/` (module with web and API routes, `actions.go`, web and API handlers, migration, model) and a DataTable-based `resources/js/pages/admin/<name>/Index.tsx` (search/sort, confirm delete, `form-fields`). Then:

1. Register it in `bootstrap/app.go` — the list order is the menu order (the command prints the import/register lines).
2. Run `laravel migrate` (or `go run . migrate`); existing tenants pick up the table and permissions with **Run migrations** on the platform console.
3. The JSON routes are already in `apiRoutes`; map public scopes in `internal/apiscope` when clients should request them by name.
4. Add English UI strings as keys and Chinese entries in `resources/js/lib/locales/zh.ts`; cover happy-path + forbidden cases in `tests/feature`.

Or create the package by hand from `modules/articles` / `modules/tasks`.

Web and API handlers of one resource share its write path: persisting, syncing and publishing events live in the module's `actions.go` (`create`, `update`, `destroy`), and both handlers only validate input and shape the response.

### Foundation and feature modules

| Kind | Modules | Handlers live in | Who may import it |
|------|---------|------------------|-------------------|
| Foundation | `core`, `platform`, `settings` | `handlers/` (settings keeps its own) | Anyone: the app doesn't run without them. Login security, log retention and the dashboard read `settings`. |
| Feature | `articles`, `tasks`, `media`, `dictionaries`, `billing`, scaffolded modules | `modules/<name>` | Only `bootstrap/` (registration) and `commands/` (scheduling their jobs). |

Feature modules depend on core (`models`, `authz`, `actions`) and foundation modules, never the reverse: core code must not import a feature module or query its tables. When one feature module needs another, say so in its package comment; `articles` needs `media` for the usage links in article bodies, so registering `articles` without `media` breaks article writes.

## Domain events

A module announces its changes as plain structs next to its model (`modules/articles/events.go`), and handlers call `events.Publish(r, articles.Created{Article: article})` once the change is saved. `Publish` reports a failing listener instead of failing the request. Side effects live in `listeners/`, never in the handler:

- An event that implements `events.Webhook` (`WebhookEvent()` + `WebhookPayload()`) reaches subscribed endpoints through `listeners.DeliverWebhooks`. Add those two methods and the event becomes a webhook, with no other wiring.
- New listeners go in `listeners.All`. Laravel doesn't discover them, so a listener left out of that list never runs.

Tests assert the event with `eventtest.New(client, eventtest.Only(...))` and call the listener directly with `client.Context()`.

## Sample: settings

`modules/settings` is a typical admin “workspace settings” package: a `settings` key/value table, Inertia edit form, and `GET`/`PUT /api/v1/settings` guarded by `settings.view` / `settings.manage`. Editors can view; only admins (or roles granted `settings.manage`) can update. Demo seed writes defaults via `Module.Demo`.
