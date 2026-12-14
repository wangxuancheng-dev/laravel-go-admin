package features

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// Require denies requests when the current tenant's plan lacks Flag.
type Require struct {
	Flag string
}

func (m Require) Handle(r *web.Request, next web.Next) *web.Response {
	if !Enabled(r, m.Flag) {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}

// Foundation features, which more than one package checks. Feature modules
// declare and check their own.
const (
	API         = "api"
	Webhooks    = "webhooks"
	Backups     = "backups"
	SSO         = "sso"
	IPAllowlist = "ip_allowlist"
	// MediaProtect covers private media files and watermarks.
	MediaProtect  = "media_protect"
	CustomDomains = "custom_domains"
)

// refreshEvery bounds how long SharedCache serves a matrix another server (or
// worker) has since changed.
const refreshEvery = 30 * time.Second

type snapshot struct {
	Catalog []models.Plan
	Matrix  map[string][]string
}

// Cache is one application's plan catalog and feature matrix as last read.
// It lives on the application's services, not in a package variable, so
// applications in one process (parallel tests) never see each other's plans.
type Cache struct {
	mu      sync.RWMutex
	matrix  map[string][]string
	catalog []models.Plan
}

// Runtime is what features needs from the application's services.
type Runtime interface {
	PlanCache() *Cache
}

func cacheOf(ctx context.Context) *Cache {
	return laravel.ServicesOf[Runtime](ctx).PlanCache()
}

// Enabled reports whether the current tenant has flag. Outside any tenant
// (tenancy off, the platform console, platform jobs) every flag is on; check a
// tenant's plan with TenantHas when gating actions against that tenant.
func Enabled(ctx context.Context, flag string) bool {
	tenant := tenancy.From(ctx).Tenant
	if !tenancy.Enabled(ctx) || tenancy.ScopeOf(ctx) == module.Platform || tenant == nil {
		return true
	}
	return TenantHas(ctx, tenant, flag)
}

// TenantHas reports whether tenant currently has flag (honours plan expiry / trial).
func TenantHas(ctx context.Context, tenant *models.Tenant, flag string) bool {
	if tenant == nil || !available(ctx, flag) {
		return false
	}
	EnsureLoaded(ctx)
	return PlanHas(ctx, tenant.EffectivePlan(date.Now(ctx)), flag)
}

// PlanHas reports whether plan includes flag.
func PlanHas(ctx context.Context, plan, flag string) bool {
	return slices.Contains(FeaturesFor(ctx, plan), flag)
}

// FeaturesFor returns feature flags for a plan (cached DB overrides or defaults).
func FeaturesFor(ctx context.Context, plan string) []string {
	plan = NormalizePlan(ctx, plan)
	c := cacheOf(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	src := c.matrix
	if src == nil {
		src = defaults(builtins())
	}
	return append([]string{}, src[plan]...)
}

// ChangePlan updates only the plan name, leaving trial and expiry dates alone.
// Stripe webhooks use this so operator-set deadlines survive subscription updates.
func ChangePlan(ctx context.Context, tenant *models.Tenant, plan string) error {
	plan = NormalizePlan(ctx, plan)
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{"plan": plan}); err != nil {
		return err
	}
	return tenancy.Forget(ctx, *tenant)
}

// SetPlan updates a tenant's plan and optional lifecycle dates on the platform database.
func SetPlan(ctx context.Context, tenant *models.Tenant, plan string, trialEnds, expires *time.Time) error {
	plan = NormalizePlan(ctx, plan)
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{
		"plan":            plan,
		"trial_ends_at":   trialEnds,
		"plan_expires_at": expires,
	}); err != nil {
		return err
	}
	return tenancy.Forget(ctx, *tenant)
}

// Offer is a feature as the entitlements pages show it.
type Offer struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// KnownFeatures lists the features the registered modules offer, and whether
// this install can provide each.
func KnownFeatures(ctx context.Context) []Offer {
	var out []Offer
	for _, f := range module.Features() {
		out = append(out, Offer{Slug: f.Slug, Name: f.Name, Available: f.Available == nil || f.Available(ctx)})
	}
	return out
}

func available(ctx context.Context, slug string) bool {
	for _, f := range module.Features() {
		if f.Slug == slug {
			return f.Available == nil || f.Available(ctx)
		}
	}
	return true
}

func known(slug string) bool {
	return slices.ContainsFunc(module.Features(), func(f module.Feature) bool { return f.Slug == slug })
}

// defaults is the matrix the modules declare for each plan's tier; saved
// plan_entitlements rows override it plan by plan.
func defaults(plans []models.Plan) map[string][]string {
	out := map[string][]string{}
	for _, plan := range plans {
		out[plan.Slug] = []string{}
		for _, feature := range module.Features() {
			if slices.Contains(feature.Tiers, plan.Tier) {
				out[plan.Slug] = append(out[plan.Slug], feature.Slug)
			}
		}
	}
	return out
}

// Matrix returns plan → features for the entitlements editor.
func Matrix(ctx context.Context) map[string][]string {
	EnsureLoaded(ctx)
	c := cacheOf(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	src := c.matrix
	if src == nil {
		src = defaults(builtins())
	}
	return clone(src)
}

// SaveMatrix replaces plan entitlements on the platform database.
func SaveMatrix(ctx context.Context, matrix map[string][]string) error {
	platform := tenancy.Platform(ctx)
	err := db.Transaction(platform, func(tx context.Context) error {
		if _, err := model.Query[models.PlanEntitlement]().Delete(tx); err != nil {
			return err
		}
		// Every plan gets a row for every feature, off ones too, so a feature
		// added later is told apart from one the platform turned off.
		for _, plan := range Plans(ctx) {
			for _, feature := range module.Features() {
				row := models.PlanEntitlement{Plan: plan, Feature: feature.Slug, Enabled: slices.Contains(matrix[plan], feature.Slug)}
				if err := model.Create(tx, &row); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	Invalidate(ctx)
	EnsureLoaded(ctx)
	return nil
}

// CopyPlan saves plan to's features as plan from has them in the loaded
// matrix; ctx is on the platform database.
func CopyPlan(ctx context.Context, from, to string) error {
	have := FeaturesFor(ctx, from)
	for _, feature := range module.Features() {
		row := models.PlanEntitlement{Plan: to, Feature: feature.Slug, Enabled: slices.Contains(have, feature.Slug)}
		if err := model.Create(ctx, &row); err != nil {
			return err
		}
	}
	return nil
}

// Invalidate clears the shared and in-process plans and entitlements cache.
func Invalidate(ctx context.Context) {
	_ = tenancy.SharedCache(ctx).Forget(ctx, "plan-features")
	c := cacheOf(ctx)
	c.mu.Lock()
	c.matrix, c.catalog = nil, nil
	c.mu.Unlock()
}

// EnsureLoaded hydrates the cache from plans and plan_entitlements via
// SharedCache Remember. A failed read keeps what it had.
func EnsureLoaded(ctx context.Context) {
	snap, err := tenancy.SharedCache(ctx).Remember(ctx, "plan-features", refreshEvery, loadSnapshot)
	c := cacheOf(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case err == nil:
		c.catalog, c.matrix = snap.Catalog, snap.Matrix
	case c.matrix == nil:
		c.catalog = builtins()
		c.matrix = defaults(c.catalog)
	}
}

func loadSnapshot(ctx context.Context) (snapshot, error) {
	platform := tenancy.Platform(ctx)
	plans, err := model.Query[models.Plan]().OrderBy("sort").OrderBy("id").Get(platform)
	var rows []models.PlanEntitlement
	if err == nil {
		rows, err = model.Query[models.PlanEntitlement]().Get(platform)
	}
	if err != nil {
		return snapshot{}, err
	}
	out := defaults(plans)
	for _, row := range rows {
		feats, ok := out[row.Plan]
		if !ok || !known(row.Feature) {
			continue
		}
		feats = slices.DeleteFunc(feats, func(f string) bool { return f == row.Feature })
		if row.Enabled {
			feats = append(feats, row.Feature)
		}
		out[row.Plan] = feats
	}
	return snapshot{Catalog: plans, Matrix: out}, nil
}

func clone(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string{}, v...)
	}
	return out
}
