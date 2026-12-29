# Changelog

## Unreleased

First release in preparation; everything below is new.

### Added
- A workspace can have its own app for members, for the App Store, Google Play and app stores in China: a shell around its site, built by the separate `laravel-go-admin-app` project. Paid orders and support replies are pushed to the phone through APNs, FCM or JPush, set up in the workspace's Settings; members can delete their account; the site links to the workspace's privacy policy. Members now stay signed in on the web for 90 days. Settings → Member app takes each store's link, for a download button on the site, and its newest build, for asking phones with an older one to update
- Operators can build a workspace's Android app from its page in the platform console and download the package; with tenancy off, administrators build the site's own app in its console. A build computer running `npm run agent` in `laravel-go-admin-app` does the work, with an API client of scope `app-builds:run`; each app's signing key is made on its first build, stored encrypted and can be downloaded as a backup
- `make:module --fields` builds a module from its field list: form, list filters, CSV download, API with its OpenAPI description, translations and a feature test
- Settings → Privacy (off by default, per workspace) masks members', support visitors' and payout accounts' phones, emails and bank account numbers, each with its own switch, in the console and `/api/v1`; the people it names see everything in the console, and "View masked personal data" (`privacy.reveal`, API scope `privacy:reveal`) shows one value at a time, logged as `personal_data.revealed`
- Visitors can add a workspace's site to their home screen (`/manifest.webmanifest`), under its own name and logo, from their browser's menu or a button on the home and account pages; needs HTTPS. No offline use or push yet
- Browser titles carry the workspace's name; until a workspace sets a site name, its pages, email and image watermarks use the tenant's name instead of the app's
- Workspace logo in tenant settings (crop on upload/library pick); login page and sidebar show it; optional logo overlay on image watermarks
- Server monitor on the platform's Maintenance page, off by default: every web, worker and scheduler process on every server reports its state, and operators are notified when one stops, a queue has no worker or a backlog, or memory or a disk fills up
- Data dictionaries module (CRUD + cached `GET /api/v1/dictionaries/{code}`)
- A sign-in at its maximum age asks to sign in again, now or within 30 minutes, instead of ending at once; every sign-in method then returns to the page the user was on. `laravel login:expire` brings local sign-ins close to their end to try it
- Login security console (password/lockout policy settings + IP allowlist middleware)
- Per-key IP allowlist for API clients (`allowed_ips`); refused calls go to the security log (`api_client.ip_denied`, once a minute per key and address) and the client list shows the latest refused address with one-click allow
- Async CSV user import task center
- Editable plan entitlements matrix (platform) and tenant “My plan” page
- Social / OIDC sign-in (`GOOGLE_*` / `GITHUB_*` / `MICROSOFT_*` / `OIDC_*`)
- Security audit logs (login/logout/2FA/passkey/impersonation) with 365-day prune, day/event/email filters, and CSV export
- OpenAPI 3 documents at `/api/v1/openapi.json` and, for visitors and member apps, `/api/public/v1/openapi.json`, with every request and response field; tests compare them with what the API reads and answers
- WebAuthn passkeys (profile register + login)
- `VERSION`, `laravel upgrade:check`, CI migrate/seed smoke, GitHub Release on `v*` tags
- TOTP two-factor authentication with recovery codes (web challenge + API token `otp`); `AUTH_REQUIRE_TWO_FACTOR` makes it mandatory
- Captcha on login and registration, on by default: self-hosted, invisible ALTCHA proof of work (no outside service), or Turnstile / hCaptcha
- Stripe Checkout / Customer Portal and signed webhook plan sync
- Media library module with single-file and chunked uploads
- Billing page for tenant workspaces
- Async operation-log exports (queue + download page)
- SSE unread notification stream and per-event notification preferences
- Notifications in each reader's language: stored as catalog key + fills, rendered per request in-app, in the recipient's last-used language by mail (queued, with a link to the console), and in the workspace's default language (new setting) in group chats
- Scheduled-task run output, tenant operation messages, self-check notes and captcha / social sign-in refusals are shown in the viewer's language
- Daily `prune-notifications` task: deletes notices read over 90 days ago and any over a year old
- Daily `prune-webhook-deliveries` task: deletes webhook delivery records over 30 days old
- Member site pages: a shared header (workspace logo and name, My account / My orders / Support, language and theme, member menu), split-screen sign-in pages, an orders list and order detail (status, paid time, payment method), changing email through a link sent to the new address, and setting a first password
- Members sign in or sign up with a phone number and a texted code (when an SMS gateway is set; a new number creates the account) and put a verified number on their account; the SMS module serves it through the new `module.PhoneCodes` hook
- Member app API under `/api/public/v1/members` (email, phone or register sign-in, profile, orders) with bearer tokens in `member_tokens` that lapse after 90 days unused and end on a password change; see docs/api.md
- Members sign in with Google, GitHub or Microsoft when `MEMBER_SOCIAL_LOGINS` names them, through their own callback (`/members/auth/{provider}/callback`), apart from staff sign-in and the IP allowlist
- Webhook-failure notices are sent at most once an hour per endpoint
- **Send test** on a webhook endpoint queues one signed `webhook.test` event, whatever it subscribes to
- Signed-in browsers on the profile and user pages (browser, OS, IP, last active); sign out one browser on any session driver, remember-me included; administrators doing so notify the owner and log `session.revoked`; daily `prune-user-sessions` task
- Sign-ins on a browser the account hasn't used are reported to its owner (in-app and email, by their security notice preferences) and logged as `login.new_device`
- App email (notices, password reset, email verification, for users and members) in HTML under the workspace's name and logo, in the reader's language; notice email links to the notification preferences
- Pages, the paused-workspace page, the SMTP test email and Alipay's fallback order subject follow the reader's or workspace's language
- Notices for new users (admin-added or signed up, to the other user managers), webhook deliveries that give up (to webhook managers), and account security changes (passkey added, two-factor cleared, signed out everywhere, disabled / enabled, to the account owner)
- Operation-log change diffs for role and settings updates
- Dashboard first-run onboarding checklist
- Console tabs left open across a release offer **Refresh now / Later** when a refresh or background poll meets the new version, instead of silently showing stale data
- Dedicated `slow` queue for tenant backup/migrate/restore/delete jobs
- Docker Compose full stack (`app`, `queue`, Postgres, Redis)
- `docs/security.md`, `CONTRIBUTING.md`, `UPGRADING.md`
