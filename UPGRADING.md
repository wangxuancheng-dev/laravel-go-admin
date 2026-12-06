# Upgrading

Run `laravel upgrade:check` after pulling for the version string and an env-key diff against `.env.example`.

Nothing has been released yet, so there is no upgrade path to follow: until the first release the schema is edited in place rather than migrated forward. After pulling a change to the migrations, rebuild your local databases:

```powershell
laravel migrate:fresh
laravel db:seed
```

With tenancy on, `migrate:fresh` drops the platform database's tenant registry but not the tenant databases themselves: delete `storage/tenants/` and create the tenants again.

From the first release on, migrations only move forward and each release lists its steps here.
