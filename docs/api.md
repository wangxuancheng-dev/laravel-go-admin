# HTTP API

The admin UI uses Inertia (session cookies). Mobile apps and other clients use the **stateless JSON API** under `/api`.

## Versioning

| Path | Role |
|------|------|
| `GET /api/version` | Framework version probe (unversioned) |
| `/api/v1/*` | Versioned application API |

## Authentication

### Personal access tokens

1. `POST /api/v1/tokens` with `{ "email", "password", "name?", "expires_in?" }`
2. Call with `Authorization: Bearer <token>`
3. Manage: `GET /api/v1/tokens`, `DELETE /api/v1/tokens/current`, `DELETE /api/v1/tokens/{id}`

### API client keys (server-to-server)

1. Authenticated user with `api.manage` creates a client: `POST /api/v1/clients` `{ "name", "scopes?" }`
2. Plain key (`ck_…`) is returned **once**
3. Call with `Authorization: Bearer ck_…` or `X-API-Key: ck_…`
4. The client acts as its owning user; `scopes` is a comma-separated list of permission slugs (or `*` for all of the owner’s permissions)
5. `DELETE /api/v1/clients/{id}` revokes the key

## Password reset

| Method | Path |
|--------|------|
| `POST` | `/api/v1/forgot-password` |
| `POST` | `/api/v1/reset-password` |

## Protected resources

| Method | Path | Permission |
|--------|------|------------|
| `GET` | `/api/v1/me` | authenticated |
| `GET` | `/api/v1/users`, `/users/{id}` | `users.view` |
| `GET` | `/api/v1/roles`, `/roles/{id}` | `roles.view` |
| `GET`/`POST`/`DELETE` | `/api/v1/clients…` | `api.manage` |
| `GET` | `/api/v1/usage` | `usage.view` (enterprise metering) |
| `GET` | `/api/v1/operation-logs?day=&tz=` | `logs.view` |
| CRUD | `/api/v1/articles…` | `articles.*` (tenant only) |

## Design rules

- Domain work in `actions/`; handlers validate, authorize, return JSON
- Timestamps are UTC
- Web UI for tokens/clients/usage lives under `/api-tokens`, `/api-clients`, `/usage`
