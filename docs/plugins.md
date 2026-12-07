# Plugins

A plugin is an optional integration that only some installs need: a login provider, a notification or SMS channel, a mail or storage driver, a payment provider. Installing one is a `go.mod` entry and one line in `bootstrap/app.go`; removing one is deleting that line and the plugin's directories.

Each plugin is two directories:

| | Where | What it holds | Imports |
| --- | --- | --- | --- |
| Package | `plugins/<name>` | Its own Go module, installed as a framework package (`laravel.Package`, see the framework's `packages.md`): the provider, channel or driver itself, configured from env | `go.laravel.com` only, never `app` |
| App module | `modules/<name>` | Everything on the app's side: workspace settings forms and their stored values, plan features, routes, the app's hooks and its feature tests in Go, beside its page sections (`<page>.tsx`) and translations (`zh.ts`), which the pages find through `import.meta.glob` | `app` foundation packages and its own `plugins/<name>`; the `.tsx` files import `@/components/...` |

Only `bootstrap/app.go` imports a plugin's app module, and only that module imports its package. No other app code names a plugin: login, notifications, mail and the settings pages reach plugins through the hooks below. That is what keeps removal down to deleting directories; `go test ./tests/lint` (`TestOnlyAPluginsOwnModuleReachesIt`) fails on an import that breaks the rule, tests included.

Plugins differ from other [modules](modules.md) in what they wrap, not in how they plug in: a business feature with screens of its own (a shop, campaigns) is a plain module with no package.

## Layout

```text
plugins/feishu/                package (own go.mod)
  feishu.go                    New, Register, config, login provider
  login.go                     Redirect/User with a Feishu app chosen per request
  bot.go                       group bot notification channel
  feishu_test.go               tests against a fake provider, with laraveltest
modules/feishu/                app module
  module.go                    Module: Packages, hooks, routes
  bot.go                       the workspace's group bot: setting, form, test send, GroupChannel, Settings section
  login.go                     the workspace's own Feishu app: setting, form, LoginProvider, Login security section
  bot_test.go, login_test.go   feature tests (package feishu_test)
  export_test.go               unexported loaders the tests read
  settings.tsx                 section on Settings (default export)
  login-security.tsx           section on Login security
  zh.ts                        its strings (zh, zhPatterns), merged into the locale
```

A plugin with nothing per workspace (a storage driver read from env, say) still has a `modules/<name>/module.go`, a few lines that list its package, so installing is always the same one line.

The reference plugin is Feishu. Its package shows both kinds of integration a package can add:

- **A login provider** ([feishu.go](../plugins/feishu/feishu.go)): `app.SocialProvider` with a `User` function that reads Feishu's profile API. The framework fixes a provider's credentials at boot, so for a Feishu app per workspace the package also runs the OAuth flow itself with credentials passed per request ([login.go](../plugins/feishu/login.go): `feishu.Redirect(r, cfg)`, `feishu.User(r, cfg)`). With tenancy on, the `FEISHU_*` app is the platform console's only, since the organizations it trusts weren't chosen by any workspace.
- **A notification channel** ([bot.go](../plugins/feishu/bot.go)): `app.NotificationChannels(BotChannel)`, with a message type (`BotMessage`), a route type (`BotRoute`) and a notifiable interface (`BotNotifiable`).

[plugins/dingtalk](../plugins/dingtalk/dingtalk.go) mirrors Feishu for DingTalk: the same hooks, routes and settings (`dingtalk_bot_*`, `dingtalk_login_*`), `dingtalk-bot` channel with HMAC-signed webhooks, and `DINGTALK_*` env. It differs in two ways. DingTalk's token endpoint takes JSON and answers in camelCase, which the framework's `social.OAuth2` can't speak, so the package registers no social provider and the platform console's login runs through `dingtalk.Redirect` / `dingtalk.User` with the env app, which the module supplies through `LoginProvider.Platform` (read at boot). And trust is by corp ID, which comes from the token response (the `corpid` scope) rather than the profile.

[plugins/smtp](../plugins/smtp/smtp.go) adds a third kind:

- **A mail driver**: `app.Mailer("smtp", transport)`, which `MAIL_MAILER=smtp` selects for the platform. A workspace's own server uses the same `smtp.Transport`, built per send from its settings with `PublicOnly` set. `plugins/smtp/smtptest` is a fake server for tests, as `mailtest` is for the framework. Removing SMTP leaves the platform with whatever other `MAIL_MAILER` is installed.

[plugins/telegram](../plugins/telegram/chat.go) is the smallest complete example: one notification channel, and a module ([modules/telegram](../modules/telegram/chat.go)) with a Settings form, a `GroupChannel` and nothing else.

[plugins/sentry](../plugins/sentry/sentry.go) is the smallest of all: no workspace settings, only `SENTRY_DSN` read in `Register`, which adds a log handler and an error report hook (`app.LogHandler`, `app.Errors`) and does nothing while the DSN is empty. [modules/sentry](../modules/sentry/module.go) is just its `Packages` line.

## Writing the package

- `New(configure ...func(*Config)) *T` returns the package. Read settings from `app.Env()` in `Register`, then apply the configure functions, so code (and tests) can override any setting.
- `Register(app *laravel.Registrar) error` may run more than once: build the same registrations every time and keep no state between calls.
- Return an error from `Register` for a setting that can never work (an unknown region), so the app refuses to start. A missing credential is not an error: the feature is just off.
- Prefix env vars, route names, commands and seeders with the plugin's name (`FEISHU_*`, `feishu.*`).
- Make outbound HTTP calls with `go.laravel.com/httpclient` and log with `slog.*Context`, so they reach the app's fakes and log channels.
- The client redacts query strings and user info from the URLs in its errors, not the path. An API that takes a secret in the path (Telegram's `/bot<token>/`) must scrub it from every error the package returns, since those reach logs, failed jobs and flash messages.
- Never import `app/...`. When the app needs something from a package, the app module adapts it to a hook.

### What goes in the package and what goes in the module

`Register` receives the framework's own `*laravel.Registrar`, unfiltered, so a package can add anything the framework's `packages.md` lists. The framework doesn't know about consoles, workspaces or tenants, though, so a few of those registrations belong in the app module instead:

| Need | Not in the package | Instead |
|---|---|---|
| Console pages, `/api/v1` routes, visitor pages | `app.Web`, `app.API`, `app.Bare`: these skip sign-in, tenancy, permissions, plan quotas and the IP allowlist | The module's `Console.Routes`, `Console.API`, `Console.Public` / `Console.PublicAPI`. Package routes are only for endpoints an outside service calls (an OAuth callback, a webhook) |
| The plugin's own tables | `app.Migrations` | The module's `Console.Migrations`, so every tenant database gets them |
| Cache, rate-limit keys, file paths per workspace | Building them in the package: it can't import `tenancy`, and `go test ./tests/lint` doesn't scan `plugins/`, so nothing catches keys shared across tenants | The module builds them with `tenancy.Key` / `tenancy.FilePath` and passes them to the package |
| A setting each workspace picks | A custom store or driver (`CacheStore`, `SessionStore`, `Mailer`, `QueueConnection`, ...): env such as `CACHE_STORE=vault` selects it for the whole install | A hook such as `WorkspaceMail`, with the package's driver built per call from the workspace's settings |

## Writing the app module

The module lists its package and fills in the hooks it needs. Feishu's ([modules/feishu/module.go](../modules/feishu/module.go)):

```go
var Module = module.Module{
	Name:     "feishu",
	Packages: func() []laravel.Package { return []laravel.Package{feishuplugin.New()} },
	Tenant: module.Console{
		Routes:   routes, // its forms: /settings/feishu-bot, /login-security/feishu
		Sections: []module.Section{botSection, loginSection},
	},
	GroupChannels:  []module.GroupChannel{botChannel},
	LoginProviders: []module.LoginProvider{workspaceLogin},
}
```

`Packages` is a function so each `bootstrap.Options()` call builds new packages, and tests never share one. Inside the module, import the package under an alias (`feishuplugin "plugins/feishu"`), since the two share a name.

### Hooks

The hook types live in [internal/module/hooks.go](../internal/module/hooks.go) and use framework types only, so foundation code depends on no plugin.

| Hook | Read by | Used for |
| --- | --- | --- |
| `Module.Packages` | `bootstrap.Options` | The framework packages to install. Social providers a package registers and has credentials for become login page buttons (`services.New` collects them through the package's `SocialLogins` method). |
| `Module.GroupChannels` | `actions.NotifyWorkspaceGroup` / `NotifyOperatorsGroup` | Team alerts (a plan ending, a failed tenant operation). Each alert has a type, a notification event key the sending module declares in `Console.GroupAlerts`. A `GroupChannel` names its notification channel, loads the workspace's `GroupRoutes` (`Workspace`), reads the operators' from env at boot (`Operators`), and builds its message (`Message`). `GroupRoutes` holds a `Default` route and one per alert type in `ByAlert`, so each type can go to a group of its own; a nil route posts nothing. An alert goes to every channel that has a route for it, queued: a queue worker posts it and retries a failed post (unless the error is `Permanent()`), so routes and messages must encode to JSON. Routes the operators' env gives an alert type no module declares stop the app from starting (`module.CheckOperatorGroups`). |
| `Module.LoginProviders` | `handlers/sociallogin` | Logins with an app each workspace configures. A `LoginProvider` lists the provider names it serves and returns the workspace's own app for one (`Workspace`: its redirect and profile), or nil; `Platform` (optional, read at boot) runs the platform console's env app itself for a provider `social.OAuth2` can't serve; `Refused` words the message for a person it turned away. For these providers the app configured in env signs people in on the platform console only. Providers configured only by env need no hook. |
| `Module.WorkspaceMail` | `mails.Workspace` | Sends a workspace's email through its own server, reporting `handled` false when the workspace has none or its plan doesn't allow one; the platform's `MAIL_MAILER` sends it then, and also takes password reset and verification emails the server failed. One module at most. |
| `Module.PaymentProviders` | `modules/payments` | A payment channel (Checkout, Notify, optional Portal / CustomerURL, Query, Payout, Balance). Register `Name`, optional `AmountScale` and `MapCredential` (credential JSON → driver Params); the admin provider dropdown and validation read this list—no core edits to add a channel. The payment core owns records, credentials/products, amount checks and idempotency; `/payments/{name}/notify` is the unified callback (Stripe still accepts `/stripe/webhook`). Notify/apply runs on the **request host DB** (tenant checkout builds tenant callback URLs; Stripe billing stays on `PLATFORM_HOST`). Collect/payout verify and query prefer the product credential stored on the payment row (`product_id` / `product_source` in metadata), with env as install-level fallback. Stripe is the card reference. JustPay-like channels live in the **portable** [`plugins/payagg`](../plugins/payagg/README.md) kit (`Driver` + registry, stdlib HTTP); [`modules/payagg`](../modules/payagg) adapts registered drivers into this hook. Drivers map unified bank codes (`payments.Banks`) to channel codes. |
| `Console.Sections` | Settings and Login security pages | A `Section` names its page (`"settings"`, `"login-security"`) and loads its props, or nil to hide it. The page receives `sections` (`[{module, props}]`) and renders `modules/<module>/<page>.tsx` for each, through `components/module-sections.tsx`. |
| `Console.GroupAlerts` | the plugins' Settings forms and env maps | The alert types the module posts to group chats in that console; a channel offers a group for each. Declare one here when a module first calls `Notify*Group` with it. |
| `Console.Routes`, `Console.Migrations`, `Module.Features` | as for any module | The plugin's forms, its own tables, and its plan entitlements (`custom_mail` belongs to `modules/smtp`). |

SMS and storage plugins add their hooks (an SMS channel, a media disk driver) when the first one is built. Don't add a hook before a plugin needs it.

### Where its settings live

A setting for the whole install (the operators' group, OAuth credentials) is an env var the package reads, or the module reads at boot (`GroupChannel.Operators`). A value per alert type goes in one variable as `alert=value` pairs, read with `module.ParseAlertMap` (`TELEGRAM_CHAT_IDS=tenant_operation.failed=-100222,plan.ending=-100333`). A setting each workspace chooses (its own Feishu group) belongs to the app module: stored in the settings key-value table under keys prefixed with the plugin's name (`feishu_bot_webhook`, through `settings.Map` / `settings.PutMany`), or in tables of its own through `Console.Migrations`, and passed to the package per send. One driver, one configuration per workspace, never one package instance per workspace.

A plugin that accepts a URL from a settings page must restrict where it sends (`feishu.ValidWebhook` allows only Feishu and Lark hosts), and stores secrets encrypted (`crypt.EncryptString`).

### Frontend

Each `.tsx` file in `modules/<name>/` named after a page (`settings.tsx`, `login-security.tsx`) default-exports the section component, which receives its props spread. Strings go in its `zh.ts` as `export const zh` (and `zhPatterns` for messages with values in them); `lib/i18n` merges every module's. A plugin carries every string it uses, even one another plugin or `lib/locales/zh.ts` also has, so it never edits the app's frontend. `tsconfig.json` and the Tailwind `@source` in `resources/css/app.css` cover `modules/`, so these files are type-checked, linted and styled like the rest.

## Installing

1. Require the module in `go.mod`. A plugin developed in this repository also needs a replace:

   ```text
   require plugins/feishu v0.0.0
   replace plugins/feishu => ./plugins/feishu
   ```

2. Add `feishu.Module` to the module list in `bootstrap/app.go`.
3. Add its variables to `.env.example`, and set them in `.env`.
4. `npm run build`: the pages pick up the sections in `modules/feishu` by themselves.

## Removing

A plugin you don't need is off already while its env vars are unset: a package with no credentials registers nothing, and the workspace forms it adds do nothing until someone fills them in. To take it out of the build:

1. Delete `feishu.Module` from `bootstrap/app.go`.
2. Delete its directories: `modules/feishu`, and `plugins/feishu` if it lives in this repository.
3. Drop it from `go.mod`: `go mod edit -droprequire=plugins/feishu -dropreplace=plugins/feishu`, then `go mod tidy`.
4. Delete its variables from `.env.example` and `.env`.
5. `go build ./... && npm run types:check && npm run build`. Nothing else names the plugin, so both pass; a failure means code outside the plugin reached into it, which `go test ./tests/lint` also reports.

What a removed plugin stored stays in each database: its settings keys and tables, which nothing reads any more. Migrations are forward-only, so dropping its tables is a new migration of the app's, if you want them gone. Removing SMTP also removes the `smtp` mailer: point `MAIL_MAILER` at another one first.

## Testing

The package tests itself from its own directory (`cd plugins/feishu && go test ./...`; CI runs every `plugins/*`). Build a minimal app with `laraveltest.New(t, laravel.Options{Packages: ...})`, and point external APIs at an `httptest.Server` through the package's config.

The app module's feature tests sit in the module (`modules/feishu/*_test.go`, package `feishu_test`), not in `tests/feature`, so they leave with it; `go test ./...` runs them. They use the helpers `app/tests` shares with `tests/feature` (`tests.Seeded`, `tests.ProvisionAcme`, `tests.Section` for a page section's props…), `FakeSocial` for logins and `plugins/smtp/smtptest` for mail. An `export_test.go` exposes what they need of the module's unexported code.

## Publishing

To ship a package from its own repository, move the directory, rename the module to its import path (`github.com/<org>/feishu`), tag a version, and replace the `replace` line with a versioned `require`. The app module and frontend directory stay in the app.
