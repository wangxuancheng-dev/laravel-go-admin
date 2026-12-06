# API changelog

Responses under `/api/v1` include:

| Header | Meaning |
|--------|---------|
| `X-API-Version` | Current version (`v1`) |
| `X-API-Changelog` | Path to this document |

## v1 (current)

### 2026-12-06

- **Media**: `PUT /api/v1/media/{id}` changes `name`, `alt`, `folder_id` (null for none) and `visibility`; fields left out are kept. Making a file private while records use it answers 422. `GET /api/v1/media-folders` lists folders; `GET /api/v1/media?folder=<id>|none` filters by folder, and `POST /api/v1/media` takes `folder_id`. Payloads carry `alt`, `folder_id`, and for large images `medium_url` (a 1280px copy; `GET /api/v1/media/{id}/medium` for private files). Uploading bytes the library already holds answers 200 with `"existing": true`. `POST /api/v1/media/{id}/replacement` (multipart `file`) replaces a file's contents and keeps its id; an image only takes an image (422 otherwise).

### 2026-12-05

- **Breaking — media pagination**: `GET /api/v1/media` pages by cursor, newest first (same shape as operation logs). `page` / numbered totals are ignored; follow `next_page_url` or pass `cursor=<next_cursor>`. Optional filters: `q` (name prefix), `kind=image|other`, `source=library|article`, `used=0|1`.
- **Breaking — users / articles / tasks pagination**: `GET /api/v1/users`, `/articles`, and `/tasks` also page by cursor (newest first). The previous 10 000-row offset cap no longer applies; use `cursor` / `next_page_url` instead of deep `page` numbers.

### 2026-12-04

- **Breaking — log pagination**: `GET /api/v1/operation-logs` and `GET /api/v1/security-logs` page by cursor, newest first. Responses carry `data`, `per_page`, `next_cursor`, `next_page_url`, `prev_cursor` and `prev_page_url`; `total`, `last_page`, `current_page` and `links` are gone, and `page` is ignored. Follow `next_page_url` (or pass `cursor=<next_cursor>`) until it is `null`. CSV exports are unchanged.
- **Deep pages** (superseded 2026-12-05 for users/articles/tasks): `page` on offset-paginated lists stopped at the first 10,000 rows.
- **OpenAPI coverage**: `GET /api/v1/openapi.json` documents every mounted `/api/v1` path (feature test asserts path+method parity).
- **Security logs API**: `GET /api/v1/security-logs` and `/security-logs/export` with `from`/`to`/`tz`/`event`/`email` filters (`security.view` / scope `security:read`).
- **Scopes contract**: API client keys accept public scopes (`articles:read`, `tasks:write`, …) mapped to permissions, or `*`. Unknown scopes are rejected.
- **Service accounts**: `POST /api/v1/clients` with `service: true` creates a key with no user; authorization is scopes-only.
- **Webhooks**: `GET/POST/DELETE /api/v1/webhooks` (`webhooks.manage`). Deliveries are HMAC-SHA256 signed (`X-Webhook-Signature: sha256=…`), logged with retry UI, and blocked from private/metadata URLs.
- **Quotas**: Authenticated `/api/v1` traffic is rate-limited per tenant plan (free 60/min + 5k/day, pro 120/min + 50k/day, enterprise 600/min).
- **Tasks**: CRUD under `/api/v1/tasks` (tenant only).
- **Notifications**: `GET /api/v1/notifications`, mark read endpoints.
- **Settings**: `GET`/`PUT /api/v1/settings` with scopes `settings:read` / `settings:write`.
- **Logs export**: `GET /api/v1/operation-logs/export` (and web `/operation-logs/export`) returns CSV (capped).
- **2FA**: Token issuance accepts `otp` when the user has TOTP enabled.
- **Media**: `GET/POST/DELETE /api/v1/media` (`media.view` / `media.manage`).

### Earlier

- Personal access tokens and user-linked API client keys
- Users, roles, articles, operation logs, usage metering
- Password reset endpoints
