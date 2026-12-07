# Realtime (Reverb)

Broadcasting is part of the framework, so there is no plugin to install. The app publishes no broadcast events of its own yet; the notification bell keeps using its server-sent stream (`/notifications/stream`) whichever connection is set. Turn Reverb on when a module you add broadcasts, or a page uses Echo or Inertia live props.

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

Then run the application, a queue worker (broadcasts go through the queue) and `laravel reverb:start`. The `VITE_REVERB_*` variables hand the browser the key, host and port, never the secret. Authorize private channels in `routes/channels.go` (`channel.Private`), and with tenancy on, name channels with the tenant in mind: Reverb knows nothing about workspaces. The framework's `broadcasting.md` and `websockets.md` have the rest.