# Modules

Feature packages plug into the consoles through an in-process registry (`internal/module`). Modules are compiled into the binary; there is no out-of-process plugin runtime. Optional integrations (a login provider, a mail driver) are [plugins](plugins.md): a package in `plugins/<name>` plus a module in `modules/<name>` that wires it in through the hooks below.

## Layout

```text
internal/module/        Module type + registry
modules/
  core/                 foundation: dashboard; users, roles, logs, API, profile, notifications, webhooks
  articles/             sample business module (plan feature: articles)
  tasks/                second sample module (sortable list + bulk actions)
  announcements/        workspace announcements with read state and pinning; platform broadcasts copied into every tenant
  appbuilds/            platform: builds a workspace's Android app on a build computer (`laravel-go-admin-app`), keeps its signing key and packages
  media/                foundation: uploads, soft-delete, "used by" links for registered usables
  approvals/            foundation: a second person approves refunds, wallet adjustments and withdrawals, once a console turns it on
  privacy/              foundation: masks customers' phones, emails and bank accounts in a workspace that turns it on
  payments/             foundation: payment core (create / notify / portal / refund / reconcile), credentials, products, tenant grants, collect methods, platform bank codes
  dictionaries/         code/value dictionaries + cached API by code
  settings/             foundation: workspace + platform settings (KV: site name, support email, timezone)
  orders/               visitor orders (`orders`): public create + pay, settled by the payments Paid / Failed events; admin list and cancel
  members/              feature: customer records; visitor register/verify/sign-in / forgot-reset / account orders (`member_id` via `/members/orders`; depends on orders)
  wallet/               feature: balance ledger (wallet_accounts, wallet_entries) fed by the payment core's events; /admin/wallet page; tenant deposit/withdrawal requests + platform review; platform manual adjust
  billing/              “My plan”; checkout/portal through payments (Stripe), or a one-off payment through a billing-scoped platform product that extends the plan
  platform/             foundation: platform console (tenants, operations, plans, entitlements)
  smtp/                 plugin module: SMTP mailer, a workspace's own mail servers (plan feature: custom_mail)
  feishu/               plugin module: a workspace's Feishu group and Feishu login app
  dingtalk/             plugin module: a workspace's DingTalk group and DingTalk login app
  wecom/                plugin module: a workspace's WeCom group and WeCom login app
  oss/, cos/            plugin modules: Aliyun OSS and Tencent COS storage disks (S3-compatible, from env)
  telegram/             plugin module: a workspace's Telegram chat for team alerts
  sms/                  plugin module: SMS code login / password reset, SMS alerts (Aliyun, Tencent)
  stripe/               plugin module: Stripe Checkout / Portal / webhooks as a PaymentProvider
  wechatpay/            plugin module: WeChat Pay native / JSAPI / H5 collect as a PaymentProvider
  alipay/               plugin module: Alipay page / wap / QR collect as a PaymentProvider
  ocean/                plugin module: Ocean / 海洋支付 collect + payout (reference for writing a payout channel; not installed)
```

Platform and tenant each keep payment credentials and products. Platform grants products to a tenant (`tenant_payment_products`); the tenant enables collect methods in `collect_methods` (`source` = `platform` or `local`). Visitors list and pay via `/pay` and `/api/public/v1/payments/methods|collect` (collect only; channel payout stays internal for wallet/admin flows). Platform owns the bank-code catalogue (`payments.Banks`: VN and CNY lists for `/pay` selection). Channels that need a channel-specific code keep `MapBankCode` (Ocean maps `VN_*`; a CN payout driver maps `CN_*` when its API documents codes). Products with `requires_bank` require a catalogue pick; others may omit the bank or still choose from the list when the currency has one.

Orders (`modules/orders`) sit on top: `POST /api/public/v1/orders` (`source`, `source_id`, `amount` in whole currency units, optional `metadata`) stores an order with a snapshot `{sku, name}` of the collect method's product (the visitor picks the amount, so the order takes no quantity or name from them), then creates the collect payment with `source=order`, `source_id` = order id and `order_id` in its metadata. Client `metadata` (up to 20 keys; reserved keys like `order_id` are ignored) is echoed on the payment payload and kept on the order/payment rows. The same `metadata` field works on `POST /api/public/v1/payments/collect`. The module's listeners on `payments.Paid` / `payments.Failed` (registered through `Module.Listeners`) mark the order, after checking amount and currency; `GET /api/public/v1/orders/{number}` reports its status.

Billing renewals through payment products: the platform prices a plan for them (Platform → Plans: payment price, currency, days per payment) and marks products `scope_use` billing or both. `/admin/billing` then lists those products next to Stripe; checkout calls `payments.CollectBillingProduct` on the platform database with the channel's callback on the platform host, and the `billing.Renew` listener extends the plan's expiry on `Paid`, from the current expiry while the same plan is still running. The same priced plans can also be paid from a matching wallet balance (`wallet: true` on checkout): billing debits the tenant ledger and records a paid `provider=wallet` payment so `Renew` runs once. A workspace with a Stripe subscription renews through Stripe only.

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
| `Routes` | Mounted inside the authenticated, operation-logged group of the console, behind `tenancy.RequireScope`, under the console's prefix: `/admin` for a tenant, `/platform` for the platform. Paths here, the `Href` of `Menus`, of notices and of `media.RegisterUsable` all leave the prefix out. Guard each route with `authz.Permission`; for record-level rules, load the record through a check like `articles.owned` (authors change their own articles, `articles.manage` changes anyone's). Handlers shared by both consoles redirect with `tenancy.Path(r, "/users")` and pages link with `useBase()`; a page only one console has may write `/admin/…` or `/platform/…`. |
| `API` | This console's `/api/v1` routes, mounted after token auth, quota and metering, behind `tenancy.RequireScope`. Guard each route with `authz.Permission` (and `features.Require` for plan-gated modules); `routes/api.go` never imports a module. |
| `Public` / `PublicAPI` | Tenant console only. Pages and `/api/public/v1` routes for visitors (pay page, public APIs): no sign-in, 120 requests a minute per visitor IP, outside the IP allowlist, the operation log and the plan's API quota. Use a path prefix of the module's own, never `/admin` or `/platform`, and `public.` route names; gate them with `features.Require` like any other route. Media's share links (`public.media.shared`) are the example. See the route layers in [api.md](api.md). A page search engines may list calls `settings.VisitorHead` for its title, description and canonical address; a private one takes the `NoIndex` middleware. |
| `Sitemap` | Tenant console only. The module's public pages, added to `/sitemap.xml` once the workspace turns on Settings → Let search engines list visitor pages. Articles is the example: an article may have its own search title and description, be kept out of search engines, or be left out of the list and sitemap (terms, a privacy policy). Give each page its head with `settings.VisitorHead`: Settings → Site description and the logo stand in for a missing description and image. |
| `Module.SharedAPI` | `/api/v1` routes served in every console. API paths have no `/admin` or `/platform` prefix (the host picks the console), so a path both consoles need can be registered only once: put it here, not in both `Console.API`s. Core uses it for `/me`, tokens, users, roles, logs and usage. |
| `Module.SharedPublic` | Public pages served on every console's host, on the terms of `Public`. The host picks the console, so a page both consoles offer is registered once, here; its handler reads the console with `tenancy.ScopeOf`. Support's visitor chat (`/support`) is the example. |
| `Module.Channels` | Authorizes the module's private and presence broadcast channels, mounted beside `routes/channels.go`. Support's agents' desk channel is the example. |
| `Module.Features` | Plan entitlements the module offers tenants, each with the tiers (`free`, `pro`, `enterprise`) whose plans include it by default. Every plan starts from a tier: the three built-in plans are their own, and one the platform adds on Platform → Plans keeps the tier of the plan it was based on. They fill the Entitlements matrix on the platform console and the tenant's *My plan* page. Gate the module's routes with `features.Require{Flag: Feature}` (web and API) and its menus with `Feature`. A feature that depends on how the install is set up sets `Available`; while that reports false the feature is off on every plan, and Entitlements greys it out but keeps its saved settings. |
| `Module.Limits` | Numbers plans cap for tenants (users, storage, API calls…), each with a default per tier, an optional `Unit` (`MB`, `days`) and `Min`, and a `Used` counter for *My plan*. They fill the limits table on Entitlements; read one with `quota.Current(ctx)[slug]` and refuse with `quota.Reached`. 0 means no limit. |
| `Module.APIScopes` | Public scopes API client keys may request for the module's routes, and the permissions each grants (`internal/apiscope` collects them). |
| `Notifications` | Notification event keys the module sends in this console; the Notification preferences page lists them. |
| `Demo` | Runs from the `database` seeder only, never when provisioning a tenant. |
| `Listeners` | Event listeners (`laravel.Listen(fn)`) merged at boot for a feature module that reacts to another's events (orders and wallet listen to `payments.Paid`). Prefer this over `listeners.All` for domain reactions. |
| `Module.WebMiddleware` | Web middleware after staff auth loads and before Inertia share (visitor sessions, request-scoped loaders). Prefer this over editing `bootstrap/app.go` for each feature. |
| `Module.Share` | Extra Inertia shared props; bootstrap merges every module's map over its defaults. Every page gets them, visitors' too: leave out what only the consoles need with `tenancy.InConsole(r)`. Return only keys this module owns (e.g. `payments` → `currencies`, `settings` → `name` / `logo_url`, `members` → `member_auth`). |
| `Module.Jobs` | Queued job types; bootstrap merges them into the app job list (with `tenancy.CheckJobs`). |
| `Module.Schedule` | Cron tasks listed on Platform → Scheduled tasks; `commands.Tasks` merges them after app-owned tasks. Keep using this for platform work or hand-written `EachTenant` fan-out. |
| `Module.TenantSchedules` | Per-tenant timed work with a chosen cadence; `commands.Tasks` expands each to a sharded enqueue on `fast`/`tenant` (see [tenancy.md](tenancy.md)). Prefer this for frequent per-tenant jobs instead of a full `EachTenant` cron. |
| `Module.CSRFExcept` | Path patterns skipped by CSRF validation (signed provider callbacks). |
| `Module.OpenWeb` | Web routes registered before the IP allowlist (provider webhooks that still need `tenancy.Resolve`). Not the same as `routes.Bare` (no session / no tenancy). |
| `Sections` | Parts the module adds to a console page (Settings, Login security), rendered from `modules/<module>/<page>.tsx`. |
| `GroupAlerts` | Alert types (notification event keys) the module posts to group chats in this console, which plugins can send to a group per type. |
| `Module.Packages`, `GroupChannels`, `LoginProviders`, `WorkspaceMail`, `PaymentProviders`, `MemberPush` | Plugin hooks: the framework packages to install, group chats for team alerts, per-workspace login apps, a workspace's own mail server, payment channels, notifications to members' phones. See [plugins.md](plugins.md#hooks). |

## Adding a module

Scaffold a starter with:

```shell
go run . make:module --name=notes
```

or with its fields:

```shell
go run . make:module --name=assets --zh=资产 --fields "name:string:名称,price:decimal:单价,bought_on:date:购买日期,status:enum(in_use=使用中|retired=已报废):状态"
```

A field is `name:type`, with an optional Chinese label after another colon. The types are `string`, `text`, `int`, `decimal` (two places), `bool`, `date` (a `YYYY-MM-DD` wall-clock value) and `enum(open=进行中|done=完成)`, whose first option is the default. The first field names the record, so it is a required `string`; without `--fields` there is only a `title`. Add instants, relations and other types by hand.

That writes `modules/<name>/` (module with web and API routes, a sample plan limit on how many records a tenant keeps, enforced in `actions.go`'s `create`, web and API handlers, migration, model, and one `Filter` that the list, its CSV download and the API list share), the list and form pages in `resources/js/pages/admin/<name>/`, a feature test, and the Chinese it was given in `modules/<name>/zh.json` and `lang/zh.json`. It lists what still needs translating; `go test ./tests/lint` fails until the field labels are in `lang/zh.json`. Run `npm run check:fix` to format the pages. Then:

1. The command registers it in `bootstrap/app.go` — that one `Register` line is the usual app.go change. Jobs, cron, CSRF exceptions, open webhooks, visitor sessions and shared props go on `Module.Jobs` / `Schedule` / `TenantSchedules` / `CSRFExcept` / `OpenWeb` / `WebMiddleware` / `Share` — not more edits in `Middleware`, `share`, `jobs.All`, `commands/schedule.go`, or `routes/web.go`.
   Plan features and limits it declares start at their defaults on every plan, even after the platform has saved the Entitlements matrix; change them there.
2. Run `laravel migrate` (or `go run . migrate`); existing tenants pick up the table and permissions with **Run migrations** on the platform console.
3. The JSON routes are already in `apiRoutes`, documented in `handlers/openapi/openapi.yaml` and compared with it by the module's test file (`moduleContracts`): when you change a field, a filter or a route, change both, or `TestOpenAPIMatchesTheAPI` fails; declare `APIScopes` when clients should request them by name.
4. Add English UI strings as keys (and Chinese in `modules/<name>/zh.json`); extend the feature test with the module's own rules. New languages register once in `locales/catalog.ts`.

Or create the package by hand from `modules/articles` / `modules/tasks`.

Web and API handlers of one resource share its write path: persisting, syncing and publishing events live in the module's `actions.go` (`create`, `update`, `destroy`), and both handlers only validate input and shape the response.

### Departments and data scope

Tenant users can belong to one department (Access → Departments, a tree), and every role has a data scope: all data, their department and the ones under it, their department only, or only their own. A user with several roles gets the widest. Everyone always sees their own records; the admin role, the platform console and service-account API keys see everything.

A module whose records belong to a user applies the scope wherever it reads them, on lists and when loading one record, so a record outside it is a 404:

```go
model.Query[Task]().Scope(authz.Visible[Task](r, "user_id"))
```

`articles` and `tasks` are the examples: the list, `owned`, the API show and the bulk `actionable` query all go through it, and `*.manage` lets someone change everyone's records *within* their scope. Users are scoped the same way by their own id (`authz.Visible[models.User](r, "id")`).

Nobody can widen their own reach: a role's scope can't be broader than the editor's, a user can only be put in a department the editor's scope covers (editors with a limited scope must pick one), and `CanManage` refuses users whose scope is broader. Departments themselves are listed and managed within the same scope (`authz.Departments`); only someone who sees all data adds top-level departments, and a department with sub-departments or users can't be deleted.

### Foundation and feature modules

| Kind | Modules | Handlers live in | Who may import it |
|------|---------|------------------|-------------------|
| Foundation | `core`, `platform`, `settings`, `media`, `approvals`, `payments`, `privacy` | `handlers/` (all but core and platform keep their own) | Anyone: the app doesn't run without them. Login security, log retention and the dashboard read `settings`; anything that embeds files uses `media`; charges go through `payments`. |
| Feature | `articles`, `announcements`, `tasks`, `dictionaries`, `orders`, `members`, `wallet`, `billing`, `support`, `appbuilds`, plugins' modules, scaffolded modules | `modules/<name>` | Only `bootstrap/` (registration) and `commands/` (scheduling their jobs). |

Feature modules depend on core (`models`, `authz`, `actions`) and foundation modules, never the reverse: core code must not import a feature module or query its tables. When one feature module needs another, say so in its package comment. `go test ./tests/lint` checks this.

A foundation module never imports the modules that use it; they register with it instead. Media is the example: settings registers its watermark loader and the workspace logo usable with `media.SetWatermarkLoader` / `media.RegisterUsable`, so media never imports settings.

### Using media from a module

Media tracks which records use each file, so the library can show "used by" links and refuse to trash a file in use. It knows nothing about those records: each consumer registers its kind once, from its own package:

```go
// modules/articles/media.go
func init() {
	media.RegisterUsable(media.Usable{
		Type:        "article",        // media_usages.usable_type, and the upload source
		Label:       "Article",        // "used by" chip
		SourceLabel: "Article editor", // media library source filter
		Href:        func(id int64) string { return "/articles/" + strconv.FormatInt(id, 10) + "/edit" },
	})
}
```

Then, whenever the record is saved, call `media.SyncUsages(ctx, "article", article.ID, article.Title, body)` (it reads `media:{id}` refs from Markdown), and `media.ClearUsages` when the record is deleted for good. Pass `mediaSource="article"` to `MarkdownField` so its uploads are filed under that source. Labels are English UI strings; add Chinese (or other locale) entries under `resources/js/lib/locales/`.

For a single-file field (a workspace logo, say), call `media.SyncIDs(ctx, "workspace", 1, label, logoID)` instead — empty ids clear the usages. Settings is the example (`modules/settings/media.go`).

Media is tenant-console only: its routes and storage live in each tenant. A platform-console feature can't reference tenant media files.

### Private files and watermarks

An upload is public (the default) or private (`visibility=private`). Public files sit on the public disk at a stable URL. Private files go to the private disk and are only served through `GET /admin/media/{id}/file` (or `/api/v1/media/{id}/file`), which needs `media.view`. Their `url` points at that route, and links to it in Markdown count as usages just like `media:{id}` refs.

Uploads are never changed. A record that wants its images watermarked asks for stamped copies where it shows them: an article with `watermark_images` gets `media.ResolveBody(ctx, body, true)`, and calls `media.PrepareWatermarks(ctx, body)` before saving so a failure stops the save. A copy is a row in `media_variants` that points back at its file, keyed by a fingerprint of the watermark settings. Saving or reading the same body again reuses it, and changing the settings makes a new one on next use. Pasting a copy's URL into a body or the library search leads back to the original. Trashing a file deletes its copies.

Every image gets a thumbnail (192px on its longest side) when it is uploaded or restored, kept as a `thumb` variant next to the file: public for a public file, private for a private one, served through `GET /admin/media/{id}/thumb`. Payloads carry it as `thumb_url`. A private image's thumbnail isn't stamped with the viewer. Images that can't be read have no thumbnail, and lists show the file itself.

Uploads count against the plan's media storage (Platform → Entitlements, `storage_mb`, 0 for unlimited). Usage is the size of every file, trashed ones included, plus their copies. An upload that would go past the limit is refused with a 422; thumbnails and watermarked copies are always made. With tenancy off there is no limit, nor for a tenant that stores files in its own bucket (the limit guards the platform's storage); the library and the plan page say so.

Thumbnails and medium copies are drawn by the queued `media.MakeSizes` job after an upload, restore, replacement or visibility change, so a large photo doesn't hold up the request; lists show the file itself until they exist. The daily `prune-orphan-media` task deletes stored objects older than a day that no file or copy row names, such as those a crash left between writing an object and its row.

Trashed files are deleted permanently 30 days after they are trashed (`media.TrashDays`, the daily `purge-media-trash` task), unless something still uses them, so they stop counting against storage.

Uploading bytes the library already holds (same SHA-256, same visibility, not trashed) returns the existing file instead of storing a copy: the API answers 200 rather than 201 and the payload carries `"existing": true`. The existing file keeps its own name and source.

Public images lose their camera metadata when stored: EXIF, XMP, IPTC and comments in a JPEG (its orientation is kept), text and EXIF chunks in a PNG, EXIF and XMP chunks in a WebP, all without re-encoding. Such metadata often says where a photo was taken. Private files are kept byte for byte; making one public strips it then. Scaled copies are drawn the way a JPEG's orientation says, as browsers show it.

Images larger than 1280px on their longest side also get a `medium` copy that size, for previews and for API clients building responsive images (`medium_url`). There is no WebP output: encoding WebP needs cgo, and images are processed in pure Go.

The library search box (and the editor's picker) matches the start of a file's name or alt text, or of the title of a record that uses it; `#12` or `media:12` finds that file, and a URL finds the file it serves. On Postgres the name, alt and usage-title columns carry pg_trgm indexes (`schemautil.SearchIndex`; plain indexes elsewhere, and on a Postgres server where the extension can't be created, with a warning in the log), so a search stays in milliseconds at hundreds of thousands of files. MySQL and MariaDB, whose collations already ignore case, search the plain indexes through a derived table of matches. The library's storage total is cached for a minute and dropped whenever a file or copy is stored, replaced or deleted. Images record their width and height when their copies are made. The picker can also show only the current user's uploads (`mine=1`), unused files, or the files the text being edited refers to (`ids=`), and its cards show size, dimensions, folder, upload time and uploader, so files with the same name can be told apart. `kind=image_no_alt` lists images still without alt text (with `used=1`, the ones readers already see), and the picker marks them.

An upload may carry its alt text (`alt`). The Markdown editor uses this for pasted or dropped images with a name that says nothing, such as `image.png` or a screenshot tool's name: given the record's title (`imageTitle`), it names them `title-YYYYMMDD-HHMMSS` and uses the title as their alt text.

The article API lists the body's images in `images`, found by their URL in the resolved body, with `width`, `height` and, when the image has a medium copy and isn't watermarked, a `srcset` such as `…/medium.jpg 1280w, …/full.jpg 1600w`, so a reader can render `<img width height srcset loading="lazy">` without layout shift.

The API also gives a body's library images their file's current alt text where the body has none of its own: an empty alt, or the file name the editor fills in. Alt text written in the body is kept, so alt text added in the library later reaches articles that already show the image.

List searches that match the start of a column use `queryutil.WhereStartsWith` (articles and tasks by title), with the columns indexed by `schemautil.SearchIndex` (or `TrigramIndex` for a column that already has a plain index, such as a unique slug), so they stay fast on Postgres and MySQL at hundreds of thousands of rows.

Articles can be filed under one category each (`category_id`, optional). Categories are one level with a name and a position; users with `articles.categories` create, rename, reorder and delete them from the articles page. Deleting a category leaves its articles uncategorized. API readers list them at `/api/v1/article-categories` and filter articles with `?category=<id>`.

Visitors see an article's `published_at` and read the newest first. It is set the first time the article is published and kept after that; the form and the API can set another time, but not one in the future.

Announcements (`modules/announcements`) are a workspace's own posts: pinned ones list first, each user has a read mark (`announcement_reads`), and publishing notifies, by their preferences (`announcement.published`), everyone holding `announcements.view`. The in-app notice keeps a short excerpt and a `href` to `/announcements/{id}` (the show page renders the full Markdown body and marks it read). Drafts are visible to users who can create, update or delete. The platform console writes broadcasts into `platform_announcements` (`platform.announcements.*` permissions); saving a published one queues `Broadcast`, which copies it into every ready tenant (`announcements.platform_id`), updates the copies on later edits, pins and unpublishing, and removes them when the broadcast is deleted. A tenant can delete its own copy, which then stays deleted; it can't edit one. Platform broadcast bodies are Markdown with https image links only: `media:` refs are rejected, since media is tenant-only. A feature module's queued job is listed in `bootstrap.scopedJobs`, since `jobs` may not import it.

Files can be renamed, given alt text (used when an image is inserted into Markdown), moved into one level of folders, and switched between public and private, one at a time or in bulk (up to 100). A file in use can't be made private, since its records' readers would lose it; bulk actions skip such files and say so.

Uploads, single or chunked, are streamed from a temporary file to the disk while their checksum is taken, so a large file never sits in memory whole; only a public image is read in, to strip its metadata. A chunked upload checks for its last part with one listing of its directory per part.

A file's contents can be replaced while it keeps its id (`POST /admin/media/{id}/replacement`, or a chunked upload with `replaces`), so every `media:{id}` reference shows the new file without editing anything. An image can only be replaced by an image. The new contents get a new stored name, so the old URL stops working; copies are made again, and growth counts against storage.

A private file can be shared with a link that works without signing in for 1 hour to 30 days (`/shared/media/{token}`, rate-limited). Only the token's hash is stored, so the link is shown once; links can be listed and revoked, and trashing the file revokes them. With viewer stamps on, a shared image is stamped with who shared it and when. That stamp is the same on every view, so it is drawn once and kept as a `shared` copy of the file (not listed with its variants); revoking a link drops the file's share copies, and the daily `prune-media-share-copies` task deletes those of links that have ended.

Settings → Image watermark sets the text (empty means the site name), position and opacity, and can also overlay the workspace logo from Branding (published stamps only; viewer stamps stay text). It also has one policy switch: stamp private images with the viewer's name, email and time on every view. That stamp is always tiled, and the browser caches it privately for five minutes.

- jpeg, png, bmp, webp and still gifs are stamped. webp comes out as png, since Go can't encode it. avif, animated gifs and images over 40 megapixels are served as they are.
- Copies made with old settings stay until their file is trashed.
- Set `WATERMARK_FONT` to a CJK font for Chinese text. The Docker image ships WenQuanYi Micro Hei.
- With a tenant S3 storage config, both disks are the same bucket. Private files are then protected only by their unguessable names, unless the bucket policy keeps `media/private/` from being read publicly. Don't make the whole bucket public-read.

## Domain events

A module announces its changes as plain structs next to its model (`modules/articles/events.go`), and handlers call `events.Publish(r, articles.Created{Article: article})` once the change is saved. `Publish` reports a failing listener instead of failing the request. Side effects live in listeners, never in the handler:

- An event that implements `events.Webhook` (`WebhookEvent()` + `WebhookPayload()`) reaches subscribed endpoints through `listeners.DeliverWebhooks`. Add those two methods and the event becomes a webhook, with no other wiring.
- Domain reactions that belong to a feature module (orders/wallet reacting to `payments.Paid`, …) go on that module's `Module.Listeners`; bootstrap merges them at boot.
- Cross-cutting infra (webhooks delivery, welcome mail, failed-operation notify) stays in `listeners.All`. Laravel doesn't discover listeners, so one left out of both places never runs.

Tests assert the event with `eventtest.New(client, eventtest.Only(...))` and call the listener directly with `client.Context()`.

## Sample: settings

`modules/settings` is a typical admin “workspace settings” package: a `settings` key/value table, Inertia edit form, and `GET`/`PUT /api/v1/settings` guarded by `settings.view` / `settings.manage`. Editors can view; only admins (or roles granted `settings.manage`) can update. Demo seed writes defaults via `Module.Demo`.

## Approvals

`modules/approvals` makes actions that move money take two people. It is off until someone with `settings.manage` and `security.manage` turns on **Settings → Approvals**, separately in each console: the platform's covers wallet adjustments and withdrawal approvals, a workspace's covers its refunds. Turning it on needs two active people with each action's permission; turning it off waits until no request is pending.

A module registers its action with `approvals.RegisterAction` from `init` (name, console, permission, `Run`), and its handler calls `approvals.Hold` before acting: true means the request was saved and the others with the permission were notified. They decide on `/approvals`; whoever asked can only cancel, and nobody decides in an impersonated session. An approved request runs once. If it fails, the request keeps the error and has to be made again. One left "In progress" was cut short: check what it did before asking again.

## Masking personal data

`modules/privacy` hides part of customers' phone numbers, emails and bank accounts. Each has its own switch in a workspace's **Settings → Privacy**, all off until someone with `settings.manage` and `security.manage` turns them on; they also name the people who always see everything (an administrator is not left out of masking unless named). It covers members, support chats' visitors, payout accounts and withdrawal requests, in the console and `/api/v1`; the platform's console always sees whole withdrawal accounts, since it pays them. Colleagues' own emails, IP addresses, the security log and what people write in chats are not masked.

For the others, `privacy.reveal` lets a person show one value at a time, each look recorded as `personal_data.revealed` in the security log. API keys and tokens get masked values unless they have it (scope `privacy:reveal`), whoever they belong to. Searches on masked fields need the whole phone or email, and new operation log entries leave out the phones or emails that are masked.

A module masks what it shows with the reader's policy (`privacy.For(ctx)`, or `privacy.ForAPI` in `/api/v1`), registers the record with `privacy.Register` (who may open it, its whole values) and renders the value with `<SensitiveValue>`. An edit form is filled with the mask, so save through `privacy.Keep`: an untouched mask keeps the stored value.

## Refunds and the wallet

The payment core records refunds in `payment_refunds`: `payments.RefundPayment` refunds part or all of a paid payment, through the channel's `PaymentProvider.Refund` when it has one, or as a manual record (money returned outside the system) when the caller says so. Amounts are in the channel's unit like the payment's, and a payment whose refunds add up to its amount becomes `refunded`. A channel without a refund API refuses a non-manual refund rather than pretend. `payments.ReconcilePending` asks the channel's `Query` about payments still pending past a cutoff and applies the answer through the same idempotent `ApplyUpdate` as a callback. A refund a channel accepted as pending is settled later by its callback (`PaymentNotifyResult.Refunds` → `payments.ApplyRefundUpdate`, found by `provider_ref`), and `payments.Statement` returns a channel's own statement through `PaymentProvider.Reconcile`. Refunding and reconciling pending payments are on the admin page `/admin/payments` (`payments.view`; refunds and reconciling need `payments.manage`).

`modules/wallet` is a feature module that imports the core; bootstrap and billing (balance plan renewals) import it. It listens to `payments.Paid` (credit, less a reported fee), `payments.PayoutSucceedEvent` and `payments.Refunded` (debits) through `Module.Listeners`. Each posting has a unique key (`payment:{id}:paid`, `payout:{id}:succeed`, `refund:{id}`), so a replayed event changes nothing. Settling a record sets its `hooks_due`, cleared once every `OnPaid` / `OnRefunded` / `OnPayout…` hook succeeded; `payments.RetryHooks`, part of `reconcile-pending-payments`, runs the ones an error or a crash left behind, so hooks must stay idempotent. A refund is debited even past zero, since the money has already gone back. A payout the channel never settles keeps its withdrawal's money held: check the channel's dashboard, then run `laravel payout:settle <id> succeed|failed`. An account is one currency in one channel unit (`scale`), so channels that count differently never mix. Billing payments are the platform's money, not the workspace's, and are skipped. With tenancy on, only payments through a platform product (`product_source=platform`) credit the wallet: a balance renews plans and is paid out by the platform, and what a workspace collects on its own credential never reached it. Top up offers online payment once such a collect method is enabled. Platform ops can open `/platform/tenants/{tenant}/wallet` (`wallet.view`) and post a credit or debit (`wallet.manage`) with a required reason; the entry note records the operator and each adjust gets its own `platform-adjust:{uuid}` key (retries are separate postings, not idempotent). Tenants with `wallet.manage` can `POST /admin/wallet/deposits` (currency, scale, whole-unit amount, optional bank transfer reference and note) or `POST /admin/wallet/withdrawals` (existing balance account, amount within balance, required receiving account for the platform payout). Rows live on the platform database (`wallet_deposit_requests`, `wallet_withdrawal_requests`). Platform reviews them at `/platform/wallet/deposits` and `/platform/wallet/withdrawals`: approve credits or debits the tenant ledger once with key `deposit:{id}` / `withdrawal:{id}`, reject leaves the ledger alone; the tenant may cancel its own pending request. The wallet page's Top up dialog offers online channel pay (`/pay`) and/or a review request; Withdraw always picks from existing currency balances.