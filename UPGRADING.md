# Upgrading

Run `laravel upgrade:check` after pulling for the version string and an env-key diff against `.env.example`.

## From previous main (pre–security audit / OpenAPI / passkeys)

1. `laravel migrate` then `laravel db:seed` (adds `security.view`, passkey tables).
2. Optional: set `WEBAUTHN_RP_ID` / `WEBAUTHN_ORIGINS` if `APP_URL` host is not enough.
3. OpenAPI: `GET /api/v1/openapi.json`.
4. Tag releases as `vX.Y.Z` matching `VERSION` to publish via `.github/workflows/release.yml`.

## From previous main (pre–2FA / billing batch)

1. Pull the latest code and run migrations on every database you use:

   ```powershell
   laravel migrate
   ```

   With tenancy on, also open each tenant in the platform console and **Run migrations**, or:

   ```powershell
   laravel tenants:migrate
   ```

2. Re-seed permissions so new module permissions (`media.*`, `billing.*`) exist (safe; does not reset passwords):

   ```powershell
   laravel db:seed
   ```

3. Review new `.env` keys from `.env.example`:

   - `CAPTCHA_DRIVER` / `CAPTCHA_SITE_KEY` / `CAPTCHA_SECRET_KEY`
   - `STRIPE_*` (optional)
   - Queue workers should listen to `slow,default` (see `package.json` `dev:queue` and Compose `queue` service)

4. Frontend: `npm install && npm run build` (or `laravel dev` locally).

5. Stripe: point the webhook to `POST /stripe/webhook` with `STRIPE_WEBHOOK_SECRET`.

No intentional breaking API removals in this batch. Personal access token issuance now accepts optional `otp` when the user has 2FA enabled (required when enabled).
