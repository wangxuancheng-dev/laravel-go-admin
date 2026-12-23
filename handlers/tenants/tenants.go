package tenants

import (
	"cmp"
	"context"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/actions/tenants"
	"app/authz"
	"app/handlers/invites"
	"app/internal/csvsafe"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/pwned"
	"app/internal/queryutil"
	"app/internal/quota"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
	"app/oplog"
)

// notPlatformHost refuses hosts the platform already routes: its own host and
// the base domain's subdomains. Custom domains are matched first, so one of
// those would take over another tenant's subdomain.
var notPlatformHost = rule.Func(func(ctx context.Context, field validation.Field) error {
	host := strings.ToLower(field.String())
	cfg := tenancy.ConfigFrom(ctx)
	if host == cfg.PlatformHost ||
		(cfg.BaseDomain != "" && (host == cfg.BaseDomain || strings.HasSuffix(host, "."+cfg.BaseDomain))) {
		return field.Fail("Use a domain outside the platform's own domains.")
	}
	return nil
})

type TenantForm struct {
	Code          string   `json:"code" transform:"lowercase"`
	Name          string   `json:"name"`
	Domains       []string `json:"domains"`
	DatabaseURL   string   `json:"database_url"`
	AdminName     string   `json:"admin_name"`
	AdminEmail    string   `json:"admin_email" transform:"lowercase"`
	AdminPassword string   `json:"admin_password"`
}

func (f *TenantForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code,
			rule.Required,
			rule.Max(50),
			rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`),
			model.Unique[models.Tenant](),
		),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Domains, rule.Max(10), rule.Each(
			rule.Max(253),
			rule.Regex(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`),
			notPlatformHost,
			model.Unique[models.TenantDomain]("host"),
		).Label("domain #:position")),
		rule.Field(&f.DatabaseURL, rule.Max(500), rule.Regex(`^(sqlite:|postgres://|mysql://|mariadb://)`)),
		rule.Field(&f.AdminName, rule.Required, rule.Max(100)),
		rule.Field(&f.AdminEmail, rule.Required, rule.Email, rule.Max(150)),
		rule.Field(&f.AdminPassword, rule.Required, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password),
	)
}

type IndexQuery struct {
	Q         string `json:"q"`
	Status    string `json:"status"`
	Migration string `json:"migration"`
	Plan      string `json:"plan"`
	Tag       string `json:"tag"`
	Ending    string `json:"ending"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Status, rule.In("", models.TenantPending, models.TenantReady, models.TenantSuspended)),
		rule.Field(&q.Migration, rule.In("",
			tenants.MigrationCurrent, tenants.MigrationPending, tenants.MigrationMigrating, tenants.MigrationFailed,
		)),
		rule.Field(&q.Plan, rule.Max(50)),
		rule.Field(&q.Tag, rule.Max(30)),
		rule.Field(&q.Ending, rule.In("", "7", "30", "expired")),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := q.filtered(date.Now(r)).With("domains", "tags").Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	if err := tenants.AttachMigrationStatuses(r, page.Items()); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("platform/tenants/Index", inertia.Props{
		"tenants":   page.WithQueryString(),
		"q":         strings.TrimSpace(q.Q),
		"status":    q.Status,
		"migration": q.Migration,
		"plan":      strings.TrimSpace(q.Plan),
		"tag":       strings.TrimSpace(q.Tag),
		"ending":    q.Ending,
		"plans":     features.Catalog(r),
		// Tags load after the list, so a large tag set never slows the first paint.
		"all_tags": inertia.Defer(allTags),
	})
}

// filtered applies q's filters, shared by the list and its export.
func (q IndexQuery) filtered(now time.Time) *model.Builder[models.Tenant] {
	query := model.Query[models.Tenant]().OrderByDesc("id")
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := queryutil.EscapeLike(term) + "%"
		query = query.WhereGroup(func(g *model.Builder[models.Tenant]) *model.Builder[models.Tenant] {
			return g.WhereLike("code", pattern, false).
				OrWhereLike("name", pattern, false).
				OrHasWhere("domains", func(d *model.Builder[models.TenantDomain]) *model.Builder[models.TenantDomain] {
					return d.WhereLike("host", pattern, false)
				})
		})
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	if plan := strings.TrimSpace(q.Plan); plan != "" {
		query = query.Where("plan", "=", plan)
	}
	if tag := strings.TrimSpace(q.Tag); tag != "" {
		query = query.HasWhere("tags", func(t *model.Builder[models.TenantTag]) *model.Builder[models.TenantTag] {
			return t.Where("tag", "=", tag)
		})
	}
	switch q.Ending {
	case "7":
		query = tenants.EndingBetween(query, now, now.AddDate(0, 0, 7))
	case "30":
		query = tenants.EndingBetween(query, now, now.AddDate(0, 0, 30))
	case "expired":
		query = tenants.Ended(query, now)
	}
	if q.Migration != "" {
		query = tenants.FilterMigration(query, q.Migration, tenants.SchemaVersion())
	}
	return query
}

// Export streams the filtered tenant list as CSV, in batches so a large
// platform never loads every tenant at once.
func Export(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query := q.filtered(date.Now(r))
	return web.StreamDownload("tenants.csv", func(w io.Writer) error {
		cw, err := csvsafe.NewWriter(w, []string{
			"id", "code", "name", "status", "migration_status", "plan", "trial_ends_at", "plan_expires_at",
			"domains", "tags", "db_driver", "stripe_customer_id", "migrated_at", "schema_version", "created_at", "notes",
		})
		if err != nil {
			return err
		}
		for batch, err := range query.With("domains", "tags").ChunkByID(r, 500) {
			if err != nil {
				return err
			}
			if err := tenants.AttachMigrationStatuses(r, batch); err != nil {
				return err
			}
			for _, tenant := range batch {
				if err := cw.Write(csvRow(tenant)...); err != nil {
					return err
				}
			}
		}
		return cw.Flush()
	})
}

func csvRow(tenant models.Tenant) []string {
	var hosts, tags []string
	for _, domain := range tenant.Domains {
		hosts = append(hosts, domain.Host)
	}
	for _, tag := range tenant.Tags {
		tags = append(tags, tag.Tag)
	}
	return []string{
		strconv.FormatInt(tenant.ID, 10),
		tenant.Code,
		tenant.Name,
		tenant.Status,
		tenant.MigrationStatus,
		tenant.Plan,
		timeCell(tenant.TrialEndsAt),
		timeCell(tenant.PlanExpiresAt),
		strings.Join(hosts, " "),
		strings.Join(tags, ", "),
		tenant.DBDriver,
		ptrCell(tenant.StripeCustomerID),
		timeCell(tenant.MigratedAt),
		ptrCell(tenant.SchemaVersion),
		tenant.CreatedAt.UTC().Format(time.RFC3339),
		ptrCell(tenant.Notes),
	}
}

func timeCell(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func ptrCell(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("platform/tenants/Form", inertia.Props{
		"database_defaults": platformDatabaseDefaults(r),
	})
}

// platformDatabaseDefaults exposes host/user hints from the platform DATABASE_URL
// (never the password) so the create/move forms can prefill MySQL/Postgres fields.
// local is always set so the UI can default host to 127.0.0.1 only in APP_ENV=local.
func platformDatabaseDefaults(r *web.Request) map[string]any {
	cfg := config.From(r)
	out := map[string]any{
		"local": cfg.App.Env == config.Local,
	}
	u, err := url.Parse(cfg.Database.URL)
	if err != nil {
		return out
	}
	driver := strings.ToLower(u.Scheme)
	switch driver {
	case "mysql", "mariadb", "postgres":
	default:
		return out
	}
	port := u.Port()
	if port == "" {
		if driver == "postgres" {
			port = "5432"
		} else {
			port = "3306"
		}
	}
	username := ""
	if u.User != nil {
		username = u.User.Username()
	}
	out["driver"] = driver
	out["host"] = u.Hostname()
	out["port"] = port
	out["username"] = username
	return out
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[TenantForm]()
	if err != nil {
		return web.Fail(err)
	}

	tenant, err := tenants.Create(r, tenants.Input{
		Code:        form.Code,
		Name:        form.Name,
		Domains:     uniqueHosts(form.Domains),
		DatabaseURL: form.DatabaseURL,
		Admin:       actions.UserInput{Name: form.AdminName, Email: form.AdminEmail, Password: form.AdminPassword},
	})
	if err != nil {
		slog.ErrorContext(r, "Tenant provisioning failed.", "code", form.Code, "error", err)
		return web.Invalid("database_url", err.Error())
	}

	i18n.Flash(r, "status", "Tenant provisioned.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

type ProfileForm struct {
	tenantID int64
	Name     string   `json:"name"`
	Domains  []string `json:"domains"`
	Notes    string   `json:"notes"`
	Tags     []string `json:"tags"`
}

func (f *ProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Notes, rule.Max(5000)),
		rule.Field(&f.Tags, rule.Max(10), rule.Each(rule.Required, rule.Max(30)).Label("tag #:position")),
		rule.Field(&f.Domains, rule.Max(10), rule.Each(
			rule.Max(253),
			rule.Regex(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`),
			notPlatformHost,
			model.Unique[models.TenantDomain]("host").
				WhereGroup(func(q *model.Builder[models.TenantDomain]) *model.Builder[models.TenantDomain] {
					return q.Where("tenant_id", "<>", f.tenantID)
				}).
				Message("That domain is already assigned to another tenant."),
		).Label("domain #:position")),
	)
}

func Update(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	form := ProfileForm{tenantID: tenant.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	profile := tenants.Profile{
		Name:    form.Name,
		Domains: uniqueHosts(form.Domains),
		Notes:   strings.TrimSpace(form.Notes),
		Tags:    uniqueTags(form.Tags),
	}
	before, err := profileSnapshot(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	if err := tenants.UpdateProfile(r, &tenant, profile); err != nil {
		return web.Fail(err)
	}
	after, err := profileSnapshot(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, before, after)
	i18n.Flash(r, "status", "Tenant profile updated.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

func Show(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}

	tenant, err = model.Query[models.Tenant]().With("domains", "tags").Find(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}

	dsn := tenant.DatabaseURL.Value

	operations, err := model.Query[models.TenantOperation]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("id").
		Limit(20).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	openInvites, err := invites.OpenForTenant(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}

	backups, err := tenants.ListBackups(r, tenant.Code)
	if err != nil {
		return web.Fail(err)
	}

	cfg := tenancy.ConfigFrom(r)
	storageSummary, err := tenancy.SummaryForTenant(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	rows := []models.Tenant{tenant}
	if err := tenants.AttachMigrationStatuses(r, rows); err != nil {
		return web.Fail(err)
	}
	tenant = rows[0]

	pendingMigrations := inertia.Defer(func(ctx context.Context) ([]string, error) {
		names, err := tenants.PendingMigrationNames(ctx, tenant)
		if err != nil {
			slog.WarnContext(ctx, "list pending migrations", "tenant", tenant.Code, "error", err)
			return []string{}, nil
		}
		return names, nil
	})

	return inertia.Render("platform/tenants/Show", inertia.Props{
		"tenant":             tenant,
		"database_url":       tenancy.MaskURL(dsn),
		"database_defaults":  platformDatabaseDefaults(r),
		"storage":            storageSummary,
		"operations":         tenants.ViewOperations(r, operations),
		"pending_migrations": pendingMigrations,
		"invites":            openInvites,
		"backups":            backups,
		"plans":              features.Catalog(r),
		"impersonation":      r.Session().Get("impersonation"),
		"stripe_url":         stripeURL(tenant),
		"history": inertia.Defer(func(ctx context.Context) ([]oplog.Entry, error) {
			if !authz.Can(r, "logs.view") {
				return []oplog.Entry{}, nil
			}
			return oplog.History(ctx, "/platform/tenants/"+strconv.FormatInt(tenant.ID, 10), oplog.HistoryLimit)
		}),
		"all_tags": inertia.Defer(func(ctx context.Context) ([]string, error) {
			if !authz.Can(r, "platform.tenants.manage") {
				return []string{}, nil
			}
			return allTags(ctx)
		}),
		"tenant_users": inertia.Optional(func(context.Context) ([]string, error) {
			// Impersonation pickers need manage; viewers must not enumerate tenant emails.
			if !authz.Can(r, "platform.tenants.manage") {
				return []string{}, nil
			}
			return userEmails(r, tenant), nil
		}),
		"backup_policy": map[string]any{
			"disk":    cmp.Or(cfg.BackupDisk, "local"),
			"keep":    quota.ForTenant(r, &tenant)[quota.BackupsKept],
			"daily":   cfg.BackupDaily,
			"encrypt": cfg.BackupEncrypt,
		},
	})
}

// userEmails lists the tenant's users for the impersonation picker. A tenant
// whose database can't be reached yet lists none; the console still renders.
func userEmails(r *web.Request, tenant models.Tenant) []string {
	if !tenant.IsServing() {
		return []string{}
	}
	ctx, err := tenancy.Enter(r, tenant)
	if err != nil {
		slog.WarnContext(r, "list tenant users", "tenant", tenant.Code, "error", err)
		return []string{}
	}
	emails, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).OrderBy("email").Limit(500).Pluck[string](ctx, "email")
	if err != nil {
		slog.WarnContext(r, "list tenant users", "tenant", tenant.Code, "error", err)
		return []string{}
	}
	return emails
}

// stripeURL links to the tenant's Stripe customer, if it has one.
func stripeURL(tenant models.Tenant) string {
	if tenant.StripeCustomerID == nil || *tenant.StripeCustomerID == "" {
		return ""
	}
	return payments.CustomerURL("stripe", *tenant.StripeCustomerID)
}

// allTags lists the tags in use on any tenant, for the tag pickers.
func allTags(ctx context.Context) ([]string, error) {
	return model.Query[models.TenantTag]().Distinct().OrderBy("tag").Limit(500).Pluck[string](ctx, "tag")
}

// uniqueTags trims tags and drops repeats that differ only in case.
func uniqueTags(tags []string) []string {
	out := []string{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.ContainsFunc(out, func(seen string) bool { return strings.EqualFold(seen, tag) }) {
			out = append(out, tag)
		}
	}
	return out
}

// uniqueHosts drops repeated hosts, keeping the first one as the primary domain.
func uniqueHosts(hosts []string) []string {
	var out []string
	for _, host := range hosts {
		if !slices.Contains(out, host) {
			out = append(out, host)
		}
	}
	return out
}

// profileSnapshot is what a profile edit can change, as the change history
// shows it: custom domains primary first, tags sorted.
func profileSnapshot(ctx context.Context, id int64) (map[string]any, error) {
	tenant, err := model.Query[models.Tenant]().With("domains", "tags").Find(ctx, id)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(tenant.Domains, func(a, b models.TenantDomain) int {
		if a.IsPrimary != b.IsPrimary {
			if a.IsPrimary {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	domains := make([]string, len(tenant.Domains))
	for i, domain := range tenant.Domains {
		domains[i] = domain.Host
	}
	tags := make([]string, len(tenant.Tags))
	for i, tag := range tenant.Tags {
		tags[i] = tag.Tag
	}
	slices.Sort(tags)
	var notes any
	if tenant.Notes != nil {
		notes = *tenant.Notes
	}
	return map[string]any{
		"name":    tenant.Name,
		"notes":   notes,
		"domains": domains,
		"tags":    tags,
	}, nil
}
