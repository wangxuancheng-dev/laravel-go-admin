# Upgrading

Run `laravel upgrade:check` after pulling for the version string and an env-key diff against `.env.example`.

Nothing has been released yet, so there is no upgrade path to follow: until the first release the schema is edited in place rather than migrated forward. After pulling a change to the migrations, rebuild your local databases:

```powershell
laravel migrate:fresh
laravel db:seed
```

With tenancy on, `migrate:fresh` drops the platform database's tenant registry but not the tenant databases themselves: delete `storage/tenants/` and create the tenants again.

The tenant console moved from the root of its host to `/admin` (`/articles` is now `/admin/articles`); route names, `/platform`, `/api` and visitors' pages kept their paths. Old bookmarks and open console tabs lead to 404, and a record's history leaves out changes logged under its old path.

From the first release on, migrations only move forward and each release lists its steps here.

## Products built on this app

A product keeps getting this app's updates with `git merge` as long as the two share history, so start one from a clone and keep this app as a second remote:

```shell
git clone https://github.com/wangxuancheng-dev/laravel-go-admin.git my-product
cd my-product
git remote rename origin base
git remote add origin <the product's own repository>
```

To take an update, on a branch of its own:

```shell
git switch -c update-base
git fetch base
git merge base/main        # or a release tag, once there are releases
go mod tidy && npm install
npm run check && npm run types:check && npm run build
go vet ./... && go test ./...
```

Then read this file and the changelog for the versions in between, and follow `laravel upgrade:check`.

### A product that started from a copy

Copied files share no history, so git can't merge and every update is ported by hand. Join the histories once:

1. Find the last commit of this app whose changes the product has **in full**. Everything up to it is recorded as already merged, and git never offers those changes again: anything skipped before that commit has to be ported by hand. When in doubt pick an older commit, which only costs some conflicts.
2. On a branch, record it. This changes no file:

   ```shell
   git remote add base https://github.com/wangxuancheng-dev/laravel-go-admin.git
   git fetch base
   git merge -s ours --allow-unrelated-histories -m "Join the base app's history" <that commit>
   git diff --stat HEAD~1 HEAD    # must print nothing
   ```

3. Merge as above from then on. The first merge has the most conflicts, since changes ported by hand after that commit meet their originals.

Merge the branch with a merge commit: a squash or rebase drops the shared history again.

### Keeping merges small

- Put the product's own work in its own `modules/<name>`, and reach the rest through `Module` hooks; the usual edit elsewhere is one line in `bootstrap/app.go`.
- Keep a module's Chinese in `modules/<name>/zh.json` rather than in the shared `locales/zh.json`.
- Fix a bug of the base app here first and merge it, rather than fixing it in each product.
- Once a product has data to keep, don't take in-place edits of migrations that have run: until the first release this app still edits them, so write a forward migration for the difference.
