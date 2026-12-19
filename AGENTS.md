# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`, `channels.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `workflows/` — Durable workflows (sample: `demo.ping`).
- `events/` — Domain events (CSV job progress: `CsvJobUpdated`; see `docs/realtime.md`).
- `listeners/` — Cross-cutting listeners (`listeners.All`); feature modules that react to another module's events use `Module.Listeners` instead.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Postgres tenant tests: set `TEST_TENANT_POSTGRES_URL` to an empty database they may wipe (e.g. `postgres://postgres@127.0.0.1:5432/tenant_ci?sslmode=disable`), with `pg_dump`/`psql` on the PATH; skipped otherwise, always run in CI
- MySQL tenant tests: set `TEST_TENANT_MYSQL_URL` to a database they may wipe (e.g. `mysql://root:secret@127.0.0.1:3306/tenant_ci`), with `mysqldump`/`mysql` on the PATH; skipped otherwise, always run in CI
- Tenancy scope guard: `go test ./tests/lint` (blocks importing `cache` outside `internal/tenancy`, `queue.Dispatch` outside `internal/tenancy`, and `rate` keys / `storage` paths that don't come from `tenancy.Key` / `tenancy.FilePath`; also runs in CI)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)
- After `npm install` on a machine that uses an npm mirror: `npm run lock:normalize`, so `package-lock.json` keeps registry.npmjs.org URLs (npm maps them to each machine's registry; CI fails on mirror URLs)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Every authenticated console page and `/api/v1` route is registered by a module in `bootstrap/app.go`: web routes in `Console.Routes`, API routes for one console in `Console.API`, API routes both consoles share (same path, the host picks the console) in `Module.SharedAPI`. Pages and API routes for visitors (pay page, public APIs) go in the tenant `Console.Public` / `Console.PublicAPI` (`/api/public/v1`): no sign-in, per-IP limits, no plan quota, outside the IP allowlist; give them a module path prefix and `public.` route names, and never send visitors to `/api/v1`. `routes/web.go` and `routes/api.go` keep only entry points outside any console (login, token issue, password reset, Stripe webhook). See `docs/api.md` for the route layers.
- Modules come in two kinds. **Foundation modules** (`core`, `platform`, `settings`, `media`, `payments`) are part of the app: `core` and `platform` keep their handlers in `handlers/` (settings, media and payments keep their own), and any code may import them. **Feature modules** (`articles`, `tasks`, `dictionaries`, `billing`, and anything from `make:module`) own their handlers, tables, permissions and menus inside `modules/<name>`; only `bootstrap/` and `commands/` (to schedule their jobs) may import them. A feature module that needs another feature module names that dependency in its package comment.
- **Plugins** (`docs/plugins.md`) are optional integrations: a package in `plugins/<name>` (its own `go.mod`, never imports `app`) and a feature module in `modules/<name>` that wires it in through `internal/module` hooks (`Packages`, `GroupChannels`, `LoginProviders`, `WorkspaceMail`, `PaymentProviders`, `Console.Sections`), with its page sections (`<page>.tsx`) and translations (`zh.json`) beside its Go code in `modules/<name>`. Nothing else names a plugin, so removing one is deleting its line in `bootstrap/app.go` and its two directories; `go test ./tests/lint` enforces it. A plugin module keeps its feature tests in its own directory, using the shared helpers in `app/tests`.
- New feature modules normally only add one `Register` line in `bootstrap/app.go`. Put jobs, cron, CSRF exceptions, signed open-web callbacks, visitor sessions and shared Inertia props on the module (`Module.Jobs`, `Schedule`, `CSRFExcept`, `OpenWeb`, `WebMiddleware`, `Share`)—do not hardcode them into `bootstrap` middleware/`share`, `jobs.All`, `commands/schedule.go`, or `routes/web.go`.
- A foundation module never imports the modules that use it: they register with it instead. Anything that stores files from the media library calls `media.RegisterUsable` from its own package's `init` and records its references, so media can show where a file is used and refuse to trash it: `media.SyncUsages` for Markdown bodies with `media:{id}` refs; `media.SyncIDs` for a single-file field such as the workspace logo (`modules/settings/media.go`).
- When a resource has both web and API handlers, put the write path (persist, sync, publish events) in one unexported function in the module's `actions.go` and keep both handlers as thin shells around it, so a new side effect can't reach only one entry point.
- The same rule holds for reads: a list's filters are one struct with a method returning the query (see `oplog.Filter`), and the list page, its CSV download and any queued export all use it. Write CSV with `csvsafe.Write` and a per-row cells function; queued exports go through `runExport` in `jobs/exports.go`.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Reuse before writing: search `resources/js/lib`, `resources/js/components`, `actions/` and `internal/` for a helper first, and when the same few lines would appear a third time, add one there instead. Existing ones to use: `confirmThen(options, dispatch)` from `useVisitLock` for confirm-then-visit; `usePollWhile(active, only)` for pages that refresh while a job runs; `inertia.Defer` for props that load after the page (not `Optional` plus a `router.reload` effect); `queryutil.CursorTotal` with `<Pagination total>` when a cursor list shows its match count (`queryutil.CountUpTo` when a capped number is enough); `<FoldedFilters list="page-name">` inside `ListFilters` to fold the less used filters of a list that has many; `FieldError` and the `*Field` components in `form-fields.tsx` for inputs and their errors (no hand-written `<p className="text-red-600">`); `actions.SignOutEverywhere` when an account change must end its access; `csvsafe.Writer` / `csvsafe.Write` for CSV. Group related form fields in one state object rather than a `useState` per field, and avoid `eslint-disable react-hooks/exhaustive-deps`.
- Keep a page file to its layout: past ~400 lines, move each card or section with its own state and actions into a component beside the page (`pages/platform/tenants/PlanCard.tsx`), sharing page-wide state through a small hook (`tenant-page.ts`).
- Frontend UI copy: no filler. Don't add `CardDescription` or intro blurbs that restate the title; keep text only for non-obvious constraints. See the `inertia-frontend` skill's **UI Copy** section.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.
- Shared cache, rate-limit keys, file paths, and unique job locks are **not** tenant-scoped by the framework. In business code use `tenancy.Cache`, `tenancy.Key`, `tenancy.FilePath`, and `tenancy.Dispatch` — never import `go.laravel.com/cache` outside `internal/tenancy` (and cache migrations). Unique jobs put the stamped tenant code in `UniqueID` via `tenancy.UniqueKey`. A storage path that is meant to be shared by every tenant takes a `// tenancy:shared` comment. See `docs/tenancy.md`.
- Time fields: instants (`timestamp` / `time.Time`) are stored in UTC, shown with `formatDateTime`, and range-filtered with the request `tz` via `clocktz.WhereRange`. Fixed wall-clock values (`YYYY-MM-DD` or `YYYY-MM-DD HH:mm:ss` strings) are stored and shown as written and stay on their own clock. Tell them apart by column and model type, not by an `_at` suffix or by whether the text includes a time. A list may have several instant ranges; each pair uses its own query keys and the same `tz`. See `docs/timezone.md`.
- Server-facing copy (validation `.Message`, flash, `web.Invalid`, notifications): use `internal/i18n` — `i18n.Msg("key")` in `Rules()`, `i18n.T` / `En` / `Flash` / `Fail` / `Invalid` in handlers, keys and `{placeholders}` in `lang/en.json` (translations in `lang/<code>.json`). `go test ./tests/lint` fails on English passed straight to `inertia.Flash` / `web.Invalid`, on keys missing from the catalog, and on fill names with no matching `{placeholder}`. UI labels stay English keys in `resources/js/lib/locales/<code>.json`.
- Notifications go through `actions.NotifyUser` / `NotifyUsersWith` / `NotifyOthersWith` with a `notifications.Notice` (by the user's preferences for its `Type`), and group alerts through `actions.Notify*Group`. Title and body are `i18n.Text`, never a finished sentence: `i18n.Key("key", fills...)` (`.With(name, i18n.Key(...))` for a fill that is itself catalog copy) or `i18n.Literal` for text a person wrote. It is stored as key + fills and rendered per reader: in-app in the request's locale, mail (queued, as a `mails.Letter` with a button to `Href` and a link to the reader's notification preferences) in the recipient's `users.locale` (recorded by `RememberLocale` on each console request) or else the workspace's default language (`settings.DefaultLocale`), group chats in the default language.
- Email the app writes is a `mails.Letter` (`resources/views/mails/letter.html`: workspace name and logo, heading, paragraphs, optional button) rendered with `.In(ctx, loc)` and queued with `mails.SenderFor(ctx).Queue`; the password reset and verification emails are `mails.ResetPassword` / `mails.Verification`, in the language of the request that asked for them. Don't queue `auth.ResetPasswordEmail` / `auth.VerificationEmail`: their copy is fixed English.
- Copy that is stored and shown later (scheduled-task run output, tenant operation messages, self-check notes) is `i18n.Text` / `i18n.Lines` too, rendered when it is shown. An error whose words reach people is `i18n.NewError("key", fills...)`; read them back with `i18n.TextOf(err)` and show them with `i18n.FlashText` / `InvalidText`.
- Adding a UI language: (1) `resources/js/lib/locales/<code>.json` + one row in `catalog.ts` (only the active language is fetched); (2) `lang/<code>.json` with the same keys as `lang/en.json` (plus optional `field.<word>` labels for framework validation sentences); the server picks up every file in `lang/` by its name. Missing translations fall back to English. Plugins keep `modules/<name>/<code>.json` (merged by filename).
- Currencies: add codes in `modules/payments/currencies.go` with `Kind` (`fiat`/`crypto`); wallet and UI derive crypto fields from that list. Settings plugin sections set `module.Section.Label`; webhook group bots share `internal/groupbot`.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Bumping `go.laravel.com`, applying the bundled `docs/upgrade.md` migrations, and verifying the suite.
