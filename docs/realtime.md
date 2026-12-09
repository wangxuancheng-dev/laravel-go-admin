# Realtime (Reverb)

Broadcasting is part of the framework, so there is no plugin to install. The
notification bell keeps using its server-sent stream (`/notifications/stream`)
whichever connection is set.

## CSV export / import progress

Queued CSV exports and user imports publish `events.CsvJobUpdated`
(`csv-job.updated`) on a **private** channel for the signed-in user:

| Console | Channel |
| --- | --- |
| Single-DB / tenant (no tenancy host) | `users.{userId}.csv-jobs` |
| Platform | `platform.users.{userId}.csv-jobs` |
| Tenant workspace | `tenants.{tenantId}.users.{userId}.csv-jobs` |

Jobs call `events.Publish`, so a missing or down Reverb server never fails the
CSV job. Exports/Imports pages keep **3s polling** as the fallback, and mark
the list as an Inertia **live prop** so it also refreshes when Echo is
connected. Echo is configured in `resources/js/app.tsx` only when
`VITE_REVERB_APP_KEY` is non-empty.

Leave `BROADCAST_CONNECTION=log` (default) when you do not run Reverb: jobs
still finish, lists still poll, and the SSE notification stream is unchanged.

| `BROADCAST_CONNECTION` | Effect |
| --- | --- |
| `log` (default) | Events are logged; nothing leaves the server, and private or presence channel subscriptions get a `403`. |
| `discard` | Events are dropped. |
| `reverb` | Events are published to a Reverb server. |

To use Reverb locally, set the connection and the credentials in `.env` (the placeholders are in `.env.example`):

```ini
BROADCAST_CONNECTION=reverb
REVERB_APP_ID=my-app
REVERB_APP_KEY=my-key
REVERB_APP_SECRET=my-secret
REVERB_HOST=localhost
REVERB_PORT=8080
REVERB_SCHEME=http
```

Then run the application, a queue worker (CSV progress broadcasts are queued),
and `laravel reverb:start`. The `VITE_REVERB_*` variables hand the browser the
key, host and port, never the secret. Authorize private channels in
`routes/channels.go`. The framework's `broadcasting.md` and `websockets.md`
have the rest.

## Production

You do **not** need WebSockets in production unless you turn Reverb on. With
`BROADCAST_CONNECTION=log` (or unset), Exports/Imports keep polling and CSV
jobs are unchanged.

If the site is HTTPS and you want live progress, the browser must use
`wss://`: set `REVERB_SCHEME=https` (and matching `VITE_REVERB_SCHEME`), put
TLS in front of Reverb (reverse proxy or managed Reverb), and keep a queue
worker running. Self-hosted `reverb:start` TLS files are for local HTTPS only;
production usually terminates TLS at the proxy or a managed cluster.
