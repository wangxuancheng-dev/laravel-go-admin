# Directory layout

Laravel Go keeps packages at the repo root (not under `app/`); the Go module is named `app`.

## Backend

| Path | Role |
|------|------|
| `main.go` | `laravel.Run(bootstrap.Options())` |
| `bootstrap/app.go` | Wiring: module registration (menu order), middleware order, migrations, seeders, services, Inertia shared props |
| `routes/web.go` | Login, logout, and each console's module routes behind auth + operation log + scope |
| `routes/api.go` | Stateless `/api/*` routes (`/api/v1` tokens + me; tenancy-resolved) |
| `apitoken/` | Bearer request guard for personal access tokens |
| `docs/api.md` | API versioning, Bearer auth, tenancy for clients |
| `internal/module/` | Module registry: `Module`, `Console`, `Permission`, `MenuItem`, and the plugin hooks (`hooks.go`) |
| `internal/i18n/` | What the app adds to `go.laravel.com/lang`: stored copy (`Text`), `Flash` / `Invalid`, cookie `locale` |
| `lang/` | Server translations for `go.laravel.com/lang`, one JSON file per locale keyed by the English text (no `en.json`; missing text falls back to English) |
| `internal/tenancy/` | Host resolution, tenant connection pool, session guard, platform connection |
| `modules/<name>/` | Feature modules (`core`, `platform` register core handlers; samples include `articles`, `tasks`, `media`, `dictionaries`, `settings`, `billing`) |
| `handlers/<resource>/` | Core resource handlers, CRUD verbs only; extra operations are sub-resources (`tenantoperations`, `tenantsuspensions`) |
| `actions/` | Multi-step domain operations shared by handlers, API, seeders (users, roles, permissions, API tokens) |
| `actions/tenants/` | Tenant lifecycle: `Create`, `Migrate`, `SetStatus`, `Backup`, `Restore`, `Delete`, orphan database pruning |
| `authz/` | Per-request user + permissions, `Permission` middleware, console home route |
| `oplog/` | Operation-log middleware |
| `models/` | Core models with their policies (`DeleteUser`, `DeleteRole`) and enums (tenant status) |
| `services/` | Process-wide services: tenancy config and the tenant connection pool |
| `database/migrations/` | Core migrations; `Tenant()` / `All()` add module migrations |
| `database/seeders/` | `database` seeder: permissions, demo accounts, module demo data |
| `database/factories/` | Test factories (`User`); a feature module's own go in its tests |
| `resources/js/lib/` | `i18n.ts` + `locales/catalog.ts` (locale registry) + `locales/*.json` (UI strings are English keys, fetched per language), `timezone.ts` (supported display zones — must match `clocktz.Supported` — and filter bounds; see [timezone](./timezone.md)), `utils.ts` (`useCan`, `useBase`) |
| `commands/` | `admin:create`, `tenants:migrate`, `workflow:demo`, and the schedule (daily log pruning per tenant) |
| `jobs/` | Queued jobs, each embedding `tenancy.Job` or `tenancy.PlatformJob`; `RunTenantOperation` performs platform operations on a tenant |
| `workflows/` | Durable workflows (`demo.ping` sample); registered in `bootstrap.Options().Workflows` |
| `listeners/` | `listeners.All` (webhooks, tenant-operation alerts, …); domain events may live next to a module |

## Frontend

| Path | Role |
|------|------|
| `resources/js/app.tsx` | Inertia entry; applies `AdminLayout` as the persistent layout of `admin/*` and `platform/*` pages |
| `resources/js/layouts/AdminLayout.tsx` | Shell for both consoles, mounted once across visits; menu comes from the server |
| `resources/js/components/page.tsx` | `Page`: a page's `<Head>` title, header actions and flash message |
| `resources/js/pages/` | `auth/`, `admin/` (tenant console), `platform/` |
| `resources/js/components/` | Data table (optional row selection, server-driven column sort, toolbar refresh via `onRefresh`, optional `columnSettingsKey` for column show/hide; see Tasks index), list filters, pagination, form fields (which translate server errors), record actions; `ui/` holds shadcn-style primitives. Optional AG Grid is per-page only — see [ag-grid.md](ag-grid.md) |
| `resources/js/lib/utils.ts` | `cn`, `useCan` (hides UI only; routes enforce access) |
| `resources/js/types/` | Shared prop and model types |

## Runtime (ignored)

`storage/database.sqlite`, `storage/tenants/`, `public/build/`, `node_modules/`, `app.exe`.
