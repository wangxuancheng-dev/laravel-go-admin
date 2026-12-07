# Plugins

A plugin is an optional integration that only some installs need: a login provider, a notification or SMS channel, a mail or storage driver, a payment provider. Installing one is a `go.mod` entry and one line in `bootstrap/app.go`; removing one is deleting that line and the plugin's directories.

Each plugin comes in two halves, plus its frontend:

| | Where | What it holds | Imports |
| --- | --- | --- | --- |
| Package | `plugins/<name>` | Its own Go module, installed as a framework package (`laravel.Package`, see the framework's `packages.md`): the provider, channel or driver itself, configured from env | `go.laravel.com` only, never `app` |
| App module | `modules/<name>` | A feature module: workspace settings forms and their stored values, plan features, routes, the app's hooks, and its feature tests | `app` foundation packages and its own `plugins/<name>` |
| Frontend | `resources/js/modules/<name>` | Settings sections and translations, found by the pages through `import.meta.glob` | — |

Only `bootstrap/app.go` imports a plugin's app module, and only that module imports its package. No other app code names a plugin: login, notifications, mail and the settings pages reach plugins through the hooks below. That is what keeps removal down to deleting directories; `go test ./tests/lint` fails on an import that breaks the rule.

Plugins differ from other [modules](modules.md) in what they wrap, not in how they plug in: a business feature with screens of its own (a shop, campaigns) is a plain module with no package.

## Layout

```text
plugins/feishu/                package (own go.mod)
  feishu.go                    New, Register, config, login provider
  login.go                     Redirect/User with a Feishu app chosen per request
  bot.go                       group bot notification channel
  feishu_test.go               tests against a fake provider, with laraveltest
modules/feishu/                app module
  module.go                    Module: Packages, hooks, routes, features
  bot.go                       the workspace's group bot: setting, form, test send
  login.go                     the workspace's own Feishu app: setting, form, login hook
  feishu_test.go               feature tests (package feishu_test, tests.New(t))
resources/js/modules/feishu/
  settings.tsx                 section on Settings
  login-security.tsx           section on Login security
  zh.ts                        its strings, merged into the locale
```

A plugin with nothing per workspace (a storage driver read from env, say) still has a `modules/<name>/module.go`, a few lines that list its package, so installing is always the same one line.

The reference plugin is Feishu. Its package shows both kinds of integration a package can add:

- **A login provider** ([feishu.go](../plugins/feishu/feishu.go)): `app.SocialProvider` with a `User` function that reads Feishu's profile API. The framework fixes a provider's credentials at boot, so for a Feishu app per workspace the package also runs the OAuth flow itself with credentials passed per request ([login.go](../plugins/feishu/login.go): `feishu.Redirect(r, cfg)`, `feishu.User(r, cfg)`). With tenancy on, the `FEISHU_*` app is the platform console's only, since the organizations it trusts weren't chosen by any workspace.
- **A notification channel** ([bot.go](../plugins/feishu/bot.go)): `app.NotificationChannels(BotChannel)`, with a message type (`BotMessage`), a route type (`BotRoute`) and a notifiable interface (`BotNotifiable`).

[plugins/smtp](../plugins/smtp/smtp.go) adds a third kind:

- **A mail driver**: `app.Mailer("smtp", transport)`, which `MAIL_MAILER=smtp` selects for the platform. A workspace's own server uses the same `smtp.Transport`, built per send from its settings with `PublicOnly` set. `plugins/smtp/smtptest` is a fake server for tests, as `mailtest` is for the framework. Removing SMTP leaves the platform with whatever other `MAIL_MAILER` is installed.

## Writing the package

- `New(configure ...func(*Config)) *T` returns the package. Read settings from `app.Env()` in `Register`, then apply the configure functions, so code (and tests) can override any setting.
- `Register(app *laravel.Registrar) error` may run more than once: build the same registrations every time and keep no state between calls.
- Return an error from `Register` for a setting that can never work (an unknown region), so the app refuses to start. A missing credential is not an error: the feature is just off.
- Prefix env vars, route names, commands and seeders with the plugin's name (`FEISHU_*`, `feishu.*`).
- Make outbound HTTP calls with `go.laravel.com/httpclient` and log with `slog.*Context`, so they reach the app's fakes and log channels.
- Never import `app/...`. When the app needs something from a package, the app module adapts it to a hook.

## Writing the app module

The module lists its package and fills in the hooks it needs:

```go
var Module = module.Module{
	Name:     "feishu",
	Packages: []laravel.Package{feishu.New()},
	Tenant: module.Console{
		Routes:   routes, // its settings forms: /settings/feishu-bot, /login-security/feishu
		Settings: []module.SettingsSection{botSection, loginSection},
	},
	GroupChannels:  []module.GroupChannel{botChannel},
	LoginProviders: []module.LoginProvider{workspaceLogin},
}
```

### Hooks

The hook types live in `internal/module` and use framework types only, so foundation code depends on no plugin.

| Hook | Read by | Used for |
| --- | --- | --- |
| `Module.Packages` | `bootstrap.Options` | The framework packages to install. Social providers a package registers and has credentials for become login page buttons, as before. |
| `Module.GroupChannels` | `actions.NotifyWorkspaceGroup` / `NotifyOperatorsGroup` | Team alerts (a plan ending, a failed tenant operation): each channel gives the workspace's route and the operators' route (from env), or none, and the message to send. An alert goes to every configured channel. |
| `Module.LoginProviders` | `handlers/sociallogin` | Logins with an app each workspace configures: which providers it adds to the login page, the redirect and profile for a provider it owns, and the reason shown when it refuses a person. Providers configured only by env need no hook. |
| `Module.WorkspaceMail` | `mails.Workspace` | The workspace's own mail transport, when its plan and settings give it one; otherwise the platform's `MAIL_MAILER` sends. |
| `Console.Settings` | Settings and Login security pages | A section: its key, which page it goes on, and the props it loads. The page renders `resources/js/modules/<name>/<page>.tsx` for each section whose props the server sent. |

SMS, storage and payment plugins add their hooks (an SMS channel, a media disk driver, a billing payment provider) when the first one is built. Don't add a hook before a plugin needs it.

### Where its settings live

A setting for the whole install (the operators' group, OAuth credentials) is an env var the package reads. A setting each workspace chooses (its own Feishu group) belongs to the app module: stored in the settings key-value table under keys prefixed with the plugin's name (`feishu_bot_webhook`), or in tables of its own through `Console.Migrations`, and passed to the package per send. One driver, one configuration per workspace, never one package instance per workspace.

A plugin that accepts a URL from a settings page must restrict where it sends (`feishu.ValidWebhook` allows only Feishu and Lark hosts), and stores secrets encrypted (`crypt.EncryptString`). Plan entitlements a plugin needs (`custom_mail` for a workspace's own server) are the module's `Features`.

## Installing

1. Require the module in `go.mod`. A plugin developed in this repository also needs a replace:

   ```text
   require plugins/feishu v0.0.0
   replace plugins/feishu => ./plugins/feishu
   ```

2. Add `feishu.Module` to the module list in `bootstrap/app.go`.
3. Add its variables to `.env.example`, and set them in `.env`.
4. `npm run build`: the pages pick up `resources/js/modules/feishu` by themselves.

## Removing

A plugin you don't need is off already while its env vars are unset: a package with no credentials registers nothing, and its settings sections hide. To take it out of the build:

1. Delete `feishu.Module` from `bootstrap/app.go`.
2. Delete its directories: `modules/feishu`, `resources/js/modules/feishu`, and `plugins/feishu` if it lives in this repository.
3. Drop it from `go.mod`: `go mod edit -droprequire=plugins/feishu -dropreplace=plugins/feishu`, then `go mod tidy`.
4. Delete its variables from `.env.example` and `.env`.
5. `go build ./... && npm run types:check`. Nothing else names the plugin, so both pass; a failure means code outside the plugin reached into it, which `go test ./tests/lint` also reports.

What a removed plugin stored stays in each database: its settings keys and tables, which nothing reads any more. Migrations are forward-only, so dropping its tables is a new migration of the app's, if you want them gone.

## Testing

The package tests itself from its own directory (`cd plugins/feishu && go test ./...`; CI runs every `plugins/*`). Build a minimal app with `laraveltest.New(t, laravel.Options{Packages: ...})`, and point external APIs at an `httptest.Server` through the package's config.

The app module's feature tests sit in the module (`modules/feishu/*_test.go`, package `feishu_test`, `tests.New(t)`), not in `tests/feature`, so they leave with it. Use `FakeSocial` for logins and `smtptest` for mail.

## Publishing

To ship a package from its own repository, move the directory, rename the module to its import path (`github.com/<org>/feishu`), tag a version, and replace the `replace` line with a versioned `require`. The app module and frontend directory stay in the app.
