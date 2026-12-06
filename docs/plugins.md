# Plugins

A plugin is a separate Go module that the app installs as a framework package (`laravel.Package`, see the framework's `packages.md`). Use one for an optional integration that only some installs need and that has no pages of its own: a login provider, a payment or SMS channel, a storage driver.

Plugins differ from [modules](modules.md):

| | Module (`modules/<name>`) | Plugin (`plugins/<name>`) |
| --- | --- | --- |
| Go module | Part of `app` | Its own `go.mod`; can't import `app` |
| Registers with | `internal/module` (menus, permissions, plan features, consoles) | `laravel.Registrar` (social providers, commands, jobs, services…) |
| Pages | Inertia pages in `resources/js/pages` | None; a settings form, if one is ever needed, comes from the app |
| Turned on by | A tenant's plan | Being listed in `bootstrap/app.go` and having its env set |

Business features with screens (a shop, campaigns) stay modules.

## Layout

```text
plugins/feishu/
  go.mod          module plugins/feishu, requires go.laravel.com only
  feishu.go       the package: New, Register, config, login provider
  login.go        Redirect/User: a login with a Feishu app chosen per request
  bot.go          group bot notification channel
  feishu_test.go  tests against a fake provider, with laraveltest
```

The reference plugin is [plugins/feishu](../plugins/feishu/feishu.go). It shows both kinds of integration a plugin can add:

- **A login provider** ([feishu.go](../plugins/feishu/feishu.go)): `app.SocialProvider` with a `User` function that reads Feishu's profile API. The framework fixes a provider's credentials at boot, so for a Feishu app per workspace the plugin also runs the OAuth flow itself with credentials passed per request ([login.go](../plugins/feishu/login.go): `feishu.Redirect(r, cfg)`, `feishu.User(r, cfg)`). The app's `sociallogin` handlers use it with the app a workspace saved under Login security; with tenancy on, the `FEISHU_*` app is the platform console's only, since the organizations it trusts weren't chosen by any workspace.
- **A notification channel** ([bot.go](../plugins/feishu/bot.go)): `app.NotificationChannels(BotChannel)`, with a message type (`BotMessage`), a route type (`BotRoute`) and a notifiable interface (`BotNotifiable`). The app sends to it like any channel; see `notifications/group.go`.

[plugins/smtp](../plugins/smtp/smtp.go) adds a third kind:

- **A mail driver**: `app.Mailer("smtp", transport)`, which `MAIL_MAILER=smtp` selects for the platform. A workspace's own server uses the same `smtp.Transport`, built per send from its settings with `PublicOnly` set. `plugins/smtp/smtptest` is a fake server for tests, as `mailtest` is for the framework.

## Writing one

- `New(configure ...func(*Config)) *T` returns the package. Read settings from `app.Env()` in `Register`, then apply the configure functions, so code (and tests) can override any setting.
- `Register(app *laravel.Registrar) error` may run more than once: build the same registrations every time and keep no state between calls.
- Return an error from `Register` for a setting that can never work (an unknown region), so the app refuses to start. A missing credential is not an error: the feature is just off.
- Prefix env vars, route names, commands and seeders with the plugin's name (`FEISHU_*`, `feishu.*`).
- Make outbound HTTP calls with `go.laravel.com/httpclient` and log with `slog.*Context`, so they reach the app's fakes and log channels.
- Never import `app/...`. When the app needs something from a plugin, the app declares an interface and checks the plugin against it.

### Hooks the app reads

| Method on the package | Used for |
| --- | --- |
| `SocialLogins(env *config.Env) []social.Provider` | The login page's buttons: the providers the plugin registered and has credentials for (`services.New` collects them) |

Add a hook here when a plugin needs one, not before.

### Where its settings live

A setting for the whole install (the operators' group, OAuth credentials) is an env var the plugin or `services.New` reads. A setting each workspace chooses (its own Feishu group) is stored by the app, in a foundation module such as `settings`, and passed to the plugin per send. Workspace email shows the full pattern: the app registers one `workspace` mailer (`mails.Workspace`) that, at delivery time, restores the tenant, then sends through the workspace's own server if its plan includes `custom_mail` and it saved one, and through the platform's `MAIL_MAILER` otherwise. Not one plugin instance per workspace: one driver, one configuration per workspace. A plugin that accepts a URL from a settings page must restrict where it sends (`feishu.ValidWebhook` allows only Feishu and Lark hosts), and secrets are stored encrypted (`crypt.EncryptString`).

## Installing

1. Require the module in `go.mod`. A plugin developed in this repository also needs a replace:

   ```text
   require plugins/feishu v0.0.0
   replace plugins/feishu => ./plugins/feishu
   ```

2. Add it to `plugins()` in `bootstrap/app.go`.
3. Add its variables to `.env.example`.

## Testing

Each plugin tests itself from its own directory (`cd plugins/feishu && go test ./...`; CI runs every `plugins/*`). Build a minimal app with `laraveltest.New(t, laravel.Options{Packages: ...})`, and point external APIs at an `httptest.Server` through the plugin's config. The app's own feature tests cover the wiring, with `FakeSocial` for logins (`tests/feature/social_login_test.go`).

## Publishing

To ship a plugin from its own repository, move the directory, rename the module to its import path (`github.com/<org>/feishu`), tag a version, and replace the `replace` line with a versioned `require`.
