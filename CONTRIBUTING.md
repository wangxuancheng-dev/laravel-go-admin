# Contributing

Thanks for helping improve Laravel Go Admin. Small, focused changes with tests are preferred over large speculative rewrites.

## Setup

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:Path = "$env:USERPROFILE\.laravel\bin;$env:Path"
copy .env.example .env   # if needed; keep APP_KEY
laravel migrate
laravel db:seed
npm install
```

Run the app with `laravel dev` (or `go run .` for the HTTP server alone).

## Before you open a PR

1. Match existing package layout: handlers stay CRUD-shaped, domain work goes in `actions/`, features that plug into menus/permissions belong in `modules/<name>/`.
2. Read [docs/modules.md](docs/modules.md) before adding a module, and [docs/tenancy.md](docs/tenancy.md) before touching shared cache, rate-limit keys, or file paths — use `tenancy.Cache` / `tenancy.Key` / `tenancy.FilePath`.
3. Prefer English UI source strings (keys in `resources/js/lib/locales/*.json`); add translations when you add user-visible text. New languages: one row in `locales/catalog.ts` + a `lang/<code>.json` file.
4. Add or extend feature tests under `tests/feature` for HTTP behaviour; keep jobs/listeners tested directly.
5. Run:

```powershell
gofmt -w .
go test ./...
go test ./tests/lint
npm run types:check
npm run check
```

Optional: `npm test` for Vitest UI helpers.

## Pull requests

- One concern per PR when practical (docs, a module, a bugfix).
- Describe *why* and how you verified (commands above).
- Do not commit `.env`, credentials, or tenant database dumps.
- Link roadmap items from [docs/roadmap.md](docs/roadmap.md) when relevant.

## Security reports

Please do not open public issues for vulnerabilities that allow account takeover, tenancy escape, or remote code execution. Prefer a private report to the maintainers; see [docs/security.md](docs/security.md) for defaults and threat model notes.
