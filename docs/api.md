# HTTP API

The admin UI uses Inertia (session cookies). Mobile apps and other clients use the **stateless JSON API** under `/api`.

| Layer | Path | For | Auth | Limits | Registered in |
|-------|------|-----|------|--------|---------------|
| Console pages | tenant `/admin/…`, platform `/platform/…` | staff | session | permissions, module plan features | `Console.Routes` |
| Integration API | `/api/v1/…` | integrations, scripts, staff apps | token or API client key | plan feature `api`, plan quota, IP allowlist | `Console.API`, `Module.SharedAPI` |
| Public pages | `/` (home page) and `/<module prefix>/…` on the tenant domain | visitors, customers | none (or the module's own customer accounts; members use `/members/login`) | 120 requests a minute per IP, module plan features; no quota, no IP allowlist | `Console.Public`; the home page in `routes/web.go` |
| Public API | `/api/public/v1/…` | visitors, customers | none (or the module's own customer accounts) | as public pages | `Console.PublicAPI` |
| Entry points | login, register, password reset, token issue | not signed in yet | each its own | sign-in lockout | `routes/web.go`, `routes/api.go` |
| Open web callbacks | payment notify / Stripe webhook | providers | signature (+ CSRF except) | none (outside IP allowlist) | `Module.OpenWeb` + `Module.CSRFExcept` |

A visitor-facing feature never calls `/api/v1`: a token in the browser is a staff credential anyone can copy, and every page view would spend the tenant's quota. Its customers are not `users` either (they would count against the plan's user limit); a module that needs customer sign-in keeps its own accounts. Public routes expose only what may be public, cache what they can with `tenancy.Cache`, and never write staff data.

## Public pay and visitor APIs

On the **tenant** host (not the platform), enabled collect methods are exposed without staff auth. They sit outside the IP allowlist and the plan's `/api/v1` quota; each group is rate-limited (~60–120 requests a minute per IP). Deep detail: [modules.md](modules.md) (payments / orders).

| Surface | Path | Role |
|---------|------|------|
| Pay page | `GET /pay` | Inertia form: pick an enabled collect method, amount, optional bank |
| Methods | `GET /api/public/v1/payments/methods` | JSON list of enabled collect methods |
| Collect | `POST /api/public/v1/payments/collect` | Start a collect payment (channel params / redirect URL in the response) |
| Create order | `POST /api/public/v1/orders` | Store an order then open collect (`source`, `source_id`, whole-unit `amount`, optional `metadata`) |
| Order status | `GET /api/public/v1/orders/{number}` | Report order / payment status |

Channel payout and refunds stay on staff console routes. Provider callbacks use `/payments/{provider}/notify` (`Module.OpenWeb`), not `/api/public/v1`.

## Member app API

Apps, H5 and mini programs sign members in under `/api/public/v1/members` (tenant host, members feature on). Sign-in answers `201` with `{token, token_type: "Bearer", member}`; send `Authorization: Bearer <token>` afterwards. A token lapses after 90 days unused and ends when the member's password changes or they are disabled. There is no captcha: each address may make 20 sign-in calls a minute, and texted codes keep the SMS module's per-number and per-address limits.

| Purpose | Route | Notes |
| --- | --- | --- |
| Email sign-in | `POST /members/tokens` | `email`, `password`, optional `device_name` |
| Register | `POST /members/register` | `name`, `email`, `password`; mails the verification link |
| Text a code | `POST /members/phone/code` | `phone`; `204`. Only when an SMS gateway is set |
| Phone sign-in | `POST /members/phone/tokens` | `phone`, `code`; a new number creates the member |
| Sign out | `DELETE /members/tokens/current` | `204` |
| Profile | `GET` / `PUT /members/me` | `PUT` takes `name` |
| Delete the account | `DELETE /members/me` | `current_password` when the member has one; `204`. Orders are kept without the member; support chats and their files go |
| Push to this phone | `PUT /members/me/device` | `provider` (`apns`, `fcm`, `jpush`) and the phone's `token`; `204`. Paid orders and support replies are then pushed; signing out stops it |
| Orders | `GET /members/me/orders?before=<id>` | `{data, next_before}`, 20 a page; `403` until verified |
| Order | `GET /members/me/orders/{number}` | includes `provider` |
| Place order | `POST /members/me/orders` | as `POST /api/public/v1/orders`, tied to the member |

A workspace's own app can also be a shell around its site: members then sign in on the web pages, and the site registers the phone itself (`PUT /members/device`). The shell is a project of its own, `laravel-go-admin-app`, and names itself in its user agent (`resources/js/lib/member-app.ts`).

## Versioning

| Path | Role |
|------|------|
| `GET /api/version` | Framework + app (`VERSION` file) probe (unversioned) |
| `GET /api/v1/openapi.json` | OpenAPI 3 document (unauthenticated; single source `handlers/openapi/openapi.yaml`) |
| `GET /api/public/v1/openapi.json` | The same for the visitors' API, on the tenant host (`handlers/openapi/public.yaml`) |
| `/api/v1/*` | Versioned application API |

Every `/api/v1` response includes `X-API-Version: v1` and `X-API-Changelog: /docs/api-changelog.md`. See [api-changelog.md](api-changelog.md).

## Authentication

### Personal access tokens

1. `POST /api/v1/tokens` with `{ "email", "password", "name?", "expires_in?" }`
2. Call with `Authorization: Bearer <token>`
3. Manage: `GET /api/v1/tokens`, `DELETE /api/v1/tokens/current`, `DELETE /api/v1/tokens/{id}`

### API client keys (server-to-server)

1. Authenticated user with `api.manage` creates a client: `POST /api/v1/clients` `{ "name", "scopes?", "service?", "allowed_ips?" }`
2. Plain key (`ck_…`) is returned **once**
3. Call with `Authorization: Bearer ck_…` or `X-API-Key: ck_…`
4. `service: true` creates a **tenant service account** (no human user); otherwise the client acts as its owning user
5. `scopes` is a comma-separated list of public scopes (below), or `*`
6. Service accounts may **update/delete** user-owned records when their scopes allow it, but **cannot create** them (no `user_id`); use a user-linked client for creates
7. `allowed_ips` (comma-separated IPs or CIDRs, empty = any) limits where the key works; `PUT /api/v1/clients/{id}` `{ "allowed_ips" }` changes it. A right key from another address gets 403 and an `api_client.ip_denied` security log entry (client, method, path, the address seen; at most one a minute per client and address). The client list shows each client's latest refused address for a week. Set `TRUSTED_PROXIES` behind a proxy, or every caller looks like the proxy
8. `DELETE /api/v1/clients/{id}` revokes the key

### Public scopes

Modules declare their scopes (`Module.APIScopes`); the built-in ones:

| Scope | Permissions |
|-------|-------------|
| `articles:read` | `articles.view` |
| `articles:write` | articles view/create/update/delete/manage |
| `tasks:read` | `tasks.view` |
| `tasks:write` | tasks view/create/update/delete |
| `users:read` / `users:write` | users view / manage |
| `roles:read` | `roles.view` |
| `logs:read` | `logs.view` |
| `security:read` | `security.view` |
| `media:read` / `media:write` | `media.view` / `media.view`+`media.manage` |
| `usage:read` | `usage.view` |
| `settings:read` | `settings.view` |
| `privacy:reveal` | `privacy.reveal` (whole phones and emails while the workspace masks them) |
| `settings:write` | `settings.view`, `settings.manage` |
| `webhooks:manage` | `webhooks.manage` |
| `app-builds:run` | `platform.app_builds.run` (platform console, or the only one with tenancy off; takes queued app builds and reads the apps' signing keys; only for the build computer) |

Dictionary lookup uses permission `dictionaries.view` (no public scope alias yet).

When issuing a personal access token for a user with 2FA enabled, include `"otp": "<code>"` in `POST /api/v1/tokens`. Failed attempts count toward the same lockout as the sign-in page, under the workspace's login security policy. With `AUTH_REQUIRE_TWO_FACTOR=true`, a user who hasn't set up 2FA gets a 422 on `otp` until they do it in the console; tokens they already hold keep working.

## Quotas

Limits on authenticated `/api/v1` calls (429 when exceeded), set per plan in Platform → Entitlements. The per-minute limit applies to each token or API client key, so one runaway integration doesn't stall the others; the daily limit is the tenant's as a whole. Public routes don't count.

| Plan | Per minute, per token | Per day, per tenant |
|------|------------|---------|
| free | 60 | 50 000 |
| pro | 120 | 500 000 |
| enterprise | 600 | unlimited |

## Password reset

| Method | Path |
|--------|------|
| `POST` | `/api/v1/forgot-password` |
| `POST` | `/api/v1/reset-password` |

## Protected resources

An overview by resource. The complete list of operations, with their parameters, is the OpenAPI document at `GET /api/v1/openapi.json` (`handlers/openapi/openapi.yaml`); feature tests fail when a registered `/api/v1` route is missing from it, or when its query, body or response fields differ from what the app reads and answers (`tests/feature/openapi_contract_test.go`; a new operation is added to that test).

| Method | Path | Permission |
|--------|------|------------|
| `GET` | `/api/v1/me` | authenticated (service accounts return `service: true`) |
| `GET` | `/api/v1/notifications` | authenticated |
| `POST` | `/api/v1/notifications/{notification}/read`, `/notifications/read-all` | authenticated |
| `GET` | `/api/v1/users`, `/users/{id}` | `users.view` (`GET` list is cursor-paginated; see changelog) |
| `GET` | `/api/v1/roles`, `/roles/{id}` | `roles.view` |
| `GET`/`POST`/`PUT`/`DELETE` | `/api/v1/clients…` | `api.manage` |
| `GET`/`POST`/`DELETE` | `/api/v1/webhooks…` | `webhooks.manage` + plan feature `webhooks` |
| `GET` | `/api/v1/usage` | `usage.view` |
| `GET` | `/api/v1/operation-logs?from=&to=&tz=` | `logs.view` |
| `GET` | `/api/v1/operation-logs/export?from=&to=&tz=` | `logs.view` (CSV download, max 5 000 rows) |
| `GET` | `/api/v1/security-logs?from=&to=&tz=&event=&email=` | `security.view` |
| `GET` | `/api/v1/security-logs/export?…` | `security.view` (CSV, max 5 000 rows) |
| `GET`/`PUT` | `/api/v1/settings` | `settings.view` / `settings.manage` |
| `GET`/`PUT` | `/api/v1/settings/watermark` | `settings.view` / `settings.manage` + plan feature `media_protect` |
| CRUD | `/api/v1/articles…` | `articles.*` + plan feature `articles` (tenant only; also needs `api`; list is cursor-paginated, `?category=<id>` narrows it; each article carries its `category`) |
| `GET` | `/api/v1/article-categories` | `articles.view` (in their order, with `articles_count`) |
| CRUD | `/api/v1/tasks…` | `tasks.*` + plan feature `tasks` (tenant only; also needs `api`; list is cursor-paginated) |
| `GET`/`POST`/`PUT`/`DELETE` | `/api/v1/media…` | `media.view` / `media.manage` (`GET` is cursor-paginated; see changelog) |
| `GET` | `/api/v1/media-folders` | `media.view` |
| CRUD | `/api/v1/members…` | `members.view` / `members.manage` + plan feature `members` (tenant only; list is cursor-paginated; an empty `password` on update keeps the current one) |
| `GET` | `/api/v1/dictionaries/{code}` | `dictionaries.view` + plan feature `dictionaries` (tenant only; live enabled items) |

## Curl examples

Issue a personal access token, then call protected endpoints:

```bash
# 1) Token
curl -s -X POST "$APP_URL/api/v1/tokens" \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"Admin123","name":"cli"}'

# 2) Me
curl -s "$APP_URL/api/v1/me" -H "Authorization: Bearer $TOKEN"

# 3) Workspace settings
curl -s "$APP_URL/api/v1/settings" -H "Authorization: Bearer $TOKEN"
curl -s -X PUT "$APP_URL/api/v1/settings" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"site_name":"Acme","support_email":"help@acme.test","default_timezone":"UTC"}'

# 4) Operation logs CSV
curl -s "$APP_URL/api/v1/operation-logs/export?tz=UTC" \
  -H "Authorization: Bearer $TOKEN" -o operation-logs.csv
```

With an API client key, use `Authorization: Bearer ck_…` or `X-API-Key: ck_…` and request scopes such as `settings:read,logs:read`.

## Webhooks

Outbound POSTs send JSON `{ event, payload, delivered }` with headers:

- `X-Webhook-Event`
- `X-Webhook-Signature: sha256=<hmac hex of raw body>`

Events include `article.*`, `task.*`, and `user.created`.

Endpoint URLs must be `http`/`https` and must not resolve to loopback, RFC1918, link-local, or cloud metadata addresses (checked on create and again on delivery). Recent deliveries (status, attempt, HTTP code, error) appear on the Webhooks admin page; failed rows can be retried. **Send test** on an endpoint queues one `webhook.test` event (payload `{ webhook_id, test: true }`) whatever events it subscribes to, so a receiver can check its URL and signature first.

## Design rules

- Domain work in `actions/`; handlers validate, authorize, return JSON
- Timestamps are UTC
- Web UI for tokens/clients/usage/webhooks lives under `/admin/api-tokens`, `/admin/api-clients`, `/admin/usage`, `/admin/webhooks`
