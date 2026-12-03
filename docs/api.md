# HTTP API

The admin UI uses Inertia (session cookies). Mobile apps and other clients use the **stateless JSON API** under `/api`.

## Versioning

| Path | Role |
|------|------|
| `GET /api/version` | Framework version probe (unversioned) |
| `/api/v1/*` | Versioned application API |

Keep new endpoints under `/api/v1`. Bump the prefix when you need a breaking change.

## Tenancy

API requests use the same host resolution as the web UI (`tenancy.Resolve`):

- Platform host → platform database (operators)
- Tenant subdomain / custom domain → that tenant’s database

Issue and store tokens **in the console (database) the host selects**. A token from tenant A does not work on tenant B’s host.

## Authentication (personal access tokens)

1. `POST /api/v1/tokens` with JSON `{ "email", "password", "name?", "expires_in?" }`  
   - `expires_in` is seconds (0 / omitted = no expiry, max one year)  
   - Rate-limited (5/min per email+IP, tenant-scoped key)  
   - Returns `{ "token", "token_type": "Bearer", "name", "expires_at", "created_at" }` — the plain `token` is shown **once**
2. Call protected routes with `Authorization: Bearer <token>`
3. Token management (authenticated):
   - `GET /api/v1/tokens` — list the caller’s tokens (hashes omitted)
   - `DELETE /api/v1/tokens/current` — revoke the bearer in use
   - `DELETE /api/v1/tokens/{id}` — revoke one owned token

Tokens are stored as SHA-256 hashes in `personal_access_tokens` (many per user). Permissions follow the user’s roles (`authz`); there is no separate API scope model yet.

## Password reset

| Method | Path | Notes |
|--------|------|-------|
| `POST` | `/api/v1/forgot-password` | `{ "email" }` — same opaque success message as the web form |
| `POST` | `/api/v1/reset-password` | `{ "token", "email", "password", "password_confirmation" }` |

Both are rate-limited (5/min per email+IP).

## Protected resources

| Method | Path | Permission |
|--------|------|------------|
| `GET` | `/api/v1/me` | authenticated |
| `GET` | `/api/v1/users`, `/api/v1/users/{id}` | `users.view` |
| `GET` | `/api/v1/operation-logs?day=&tz=` | `logs.view` |
| `GET`/`POST` | `/api/v1/clients` | `users.manage` (server-to-server API keys sketch) |
| `GET`/`POST`/`PUT`/`DELETE` | `/api/v1/articles…` | `articles.*` (tenant console only) |

Authenticated `/api/v1` hits also increment a daily metering counter when the tenant plan includes `metering`.

## Errors

API errors are JSON: validation → `422`, missing/invalid/expired bearer → `401`. Match the framework’s usual envelopes.

## Design rules

- Put domain work in `actions/`; API handlers only validate, authorize, and return `web.JSON`
- Web (Inertia) and API share the same actions and models
- Timestamps in responses are UTC; clients apply display timezones
- Prefer personal access tokens for user clients; use `api_clients` keys for machine-to-machine sketches
