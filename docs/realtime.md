# Realtime (Reverb)

Broadcasting is part of the framework, so there is no plugin to install. The
notification bell keeps using its server-sent stream (`/admin/notifications/stream`)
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

## Local development

To try live updates on your machine, set the connection and credentials in
`.env` (placeholders are in `.env.example`):

```ini
BROADCAST_CONNECTION=reverb
REVERB_APP_ID=my-app
REVERB_APP_KEY=my-key
REVERB_APP_SECRET=my-secret
REVERB_HOST=localhost
REVERB_PORT=8080
REVERB_SCHEME=http
```

Then start the dev processes with `npm run dev`. It runs the app, the queue
worker (CSV progress broadcasts are queued), Vite, and Reverb (`dev:reverb`,
which runs `go run . reverb:start --debug` and logs each connection). Reverb
only starts when `BROADCAST_CONNECTION=reverb`; otherwise that process idles.
Run `npm run dev:reverb` alone to start just the server.

The `VITE_REVERB_*` variables hand the browser the key, host and port, never the
secret. Restart `npm run dev` after changing `.env` so Vite picks them up.
Authorize private channels in `routes/channels.go`. The framework's
`broadcasting.md` and `websockets.md` have the rest.

## Production

**Default recommendation:** keep `BROADCAST_CONNECTION=log` in production until
you have a real need for live updates. Polling already covers Exports/Imports.

When you do need realtime:

1. Prefer a **managed** Reverb / WebSocket service (TLS and scaling included).
2. Self-host only if managed is not an option. `laravel reverb:start` is for
   local use: one process, in-memory state, does not scale across hosts.

### Env checklist (managed or self-hosted)

```ini
BROADCAST_CONNECTION=reverb
REVERB_APP_ID=...
REVERB_APP_KEY=...
REVERB_APP_SECRET=...          # server only; never expose to Vite
REVERB_HOST=ws.example.com     # hostname browsers and the app use
REVERB_PORT=443
REVERB_SCHEME=https            # browser uses wss:// when scheme is https
REVERB_APP_ALLOWED_ORIGINS=example.com,*.example.com

VITE_REVERB_APP_KEY="${REVERB_APP_KEY}"
VITE_REVERB_HOST="${REVERB_HOST}"
VITE_REVERB_PORT="${REVERB_PORT}"
VITE_REVERB_SCHEME="${REVERB_SCHEME}"
```

Also required:

- A **queue worker** (broadcasts are queued).
- Rebuild frontend assets after changing `VITE_REVERB_*`.
- Channel auth stays on the app: Echo calls `POST /broadcasting/auth` on the
  same host as the console (already wired via `routes/channels.go`).

### Managed Reverb

Point the `REVERB_*` / `VITE_REVERB_*` variables at the provider's cluster. Do
not run `reverb:start` on your app servers. HTTPS pages need
`REVERB_SCHEME=https` so Echo opens `wss://`.

### Self-hosted behind nginx

Run Reverb on loopback (or a private network), terminate TLS on nginx, and
proxy both the WebSocket and Reverb's HTTP publish API:

```ini
# App + Vite (public hostname)
REVERB_HOST=example.com
REVERB_PORT=443
REVERB_SCHEME=https

# reverb:start bind (private)
REVERB_SERVER_HOST=127.0.0.1
REVERB_SERVER_PORT=8080
# Optional path prefix if the proxy mounts Reverb under /reverb:
# REVERB_SERVER_PATH=/reverb
```

Example nginx site (same certificate as the app; adjust upstream port/path):

```nginx
# WebSocket + Reverb HTTP API on the public host.
# Echo connects to wss://example.com/app/... ; the app publishes over https://.
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

upstream reverb {
    server 127.0.0.1:8080;
}

server {
    listen 443 ssl http2;
    server_name example.com;

    # ssl_certificate / ssl_certificate_key ...

    # Pusher-compatible paths Reverb serves (WebSocket + HTTP API).
    location /app/ {
        proxy_pass http://reverb;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_read_timeout 60s;
    }

    location /apps/ {
        proxy_pass http://reverb;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # Your usual app proxy (Go binary) stays as today...
}
```

If you mount Reverb under a path prefix, set `REVERB_SERVER_PATH` to that
prefix and proxy the same prefix to Reverb. Keep `TRUSTED_PROXIES` correct so
the app sees HTTPS behind the proxy.

Process checklist for self-host:

1. App (HTTPS) + queue worker + `laravel reverb:start` (or a supervised equivalent).
2. nginx as above with `Upgrade` / `Connection` for `/app/`.
3. Matching `REVERB_*` and rebuilt `VITE_REVERB_*` assets.
4. Smoke-test: queue a CSV export while the Exports page is open; with Reverb
   up the list should refresh without waiting for the 3s poll.
