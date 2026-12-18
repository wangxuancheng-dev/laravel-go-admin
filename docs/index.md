---
layout: home

hero:
  name: Laravel Go Admin
  text: Admin starter
  tagline: RBAC, modules, API, payments, and ops — optional multi-tenant SaaS when you need it. Built on Laravel Go + Inertia.
  actions:
    - theme: brand
      text: Get started
      link: /getting-started
    - theme: alt
      text: Modules
      link: /modules
    - theme: alt
      text: HTTP API
      link: /api

features:
  - title: In-process modules
    details: Feature packages register routes, menus, and permissions through an in-process registry — no out-of-process plugin runtime.
    link: /modules
    linkText: Read modules
  - title: Optional tenancy
    details: Leave it off for a single console, or turn on DB-per-tenant platform and workspace consoles with scoped cache, rate keys, and storage.
    link: /tenancy
    linkText: Read tenancy
  - title: Plugins
    details: Optional integrations (login, mail, storage, payments, SMS) wire in through module hooks and can be removed cleanly.
    link: /plugins
    linkText: Read plugins
  - title: HTTP API
    details: Bearer `/api/v1`, public visitor APIs, OpenAPI, quotas, and webhooks.
    link: /api
    linkText: Read API
  - title: Security
    details: IP allowlists, SSRF-checked webhooks, HSTS/CSP in production, and tenancy scope guards in CI.
    link: /security
    linkText: Read security
  - title: Observability
    details: Local Jaeger / Prometheus / Grafana and production recipes for traces and metrics.
    link: /observability
    linkText: Read observability
---

## Screenshots

<div class="screenshot-grid">
  <figure>
    <img src="./screenshots/login.png" alt="Login" />
    <figcaption>Login</figcaption>
  </figure>
  <figure>
    <img src="./screenshots/console.png" alt="Platform console" />
    <figcaption>Platform dashboard</figcaption>
  </figure>
  <figure>
    <img src="./screenshots/tenants.png" alt="Tenants" />
    <figcaption>Tenant lifecycle</figcaption>
  </figure>
  <figure>
    <img src="./screenshots/users.png" alt="Users" />
    <figcaption>Users &amp; roles</figcaption>
  </figure>
  <figure>
    <img src="./screenshots/tenant.png" alt="Tenant console" />
    <figcaption>Tenant console</figcaption>
  </figure>
  <figure>
    <img src="./screenshots/pay.png" alt="Public pay page" />
    <figcaption>Visitor pay page</figcaption>
  </figure>
</div>

## Browse

| Topic | Page |
|-------|------|
| Getting started | [getting-started](/getting-started) |
| Modules | [modules](/modules) |
| Plugins | [plugins](/plugins) · [catalog](/plugins-catalog) |
| Tenancy | [tenancy](/tenancy) |
| Time and timezone | [timezone](/timezone) |
| HTTP API | [api](/api) · [changelog](/api-changelog) |
| Deploy | [deploy](/deploy) |
| Security | [security](/security) |
| Layout | [directory-layout](/directory-layout) |
| Observability | [observability](/observability) |
| Realtime | [realtime](/realtime) |
| AG Grid | [ag-grid](/ag-grid) |
| Roadmap | [roadmap](/roadmap) |

<div class="home-note">

Local preview: <code>npm run docs:dev</code> from the repo root (after <code>npm install</code> in <code>docs/</code>). App install steps: <a href="./getting-started">Getting started</a>.

</div>
