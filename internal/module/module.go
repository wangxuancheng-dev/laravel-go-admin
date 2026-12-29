// Package module is the in-process plugin registry. A module declares what it
// contributes to each console; bootstrap registers modules in menu order.
package module

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

type Scope string

const (
	Tenant   Scope = "tenant"
	Platform Scope = "platform"
)

// Path is path under the console's prefix: /admin for a tenant's console,
// /platform for the platform's. The rest of a host is for visitors' pages and
// the sign-in both consoles share.
func (s Scope) Path(path string) string {
	if s == Platform {
		return "/platform" + path
	}
	return "/admin" + path
}

type Permission struct {
	Slug  string
	Name  string
	Group string
	// Roles lists the default roles (besides admin, which has every permission) that receive it.
	Roles []string
	// When, if set, leaves the permission out unless it reports true, for one
	// this install has no use for.
	When func(ctx context.Context) bool
}

// Feature is a plan entitlement a module offers tenants. Tiers lists the
// tiers (models.Tiers) whose plans include it unless the platform has saved a
// choice for the plan.
type Feature struct {
	Slug  string
	Name  string
	Tiers []string
	// Available, when set, reports whether this install can provide the
	// feature at all (backups need daily backups switched on, say). An
	// unavailable feature is off on every plan.
	Available func(ctx context.Context) bool
}

// Limit is a number a plan caps for tenants, such as how many users they may
// have. Tiers gives the default for each tier's plans, kept unless the
// platform saves its own; a tier left out, or 0, has no limit.
type Limit struct {
	Slug string
	Name string
	// Unit tells pages how to show the value: "", "MB" or "days".
	Unit string
	// Min is the smallest limit a plan may set, when one is needed.
	Min   int
	Tiers map[string]int
	// Used, when set, counts what the current tenant uses of it.
	Used func(ctx context.Context) (int64, error)
}

// APIScope is a public API scope an API client key may be limited to, and
// the permissions it grants.
type APIScope struct {
	Name        string
	Permissions []string
}

type MenuItem struct {
	Title      string `json:"title"`
	Href       string `json:"href"`
	Icon       string `json:"icon"`
	Permission string `json:"permission,omitempty"`
	// Feature hides the item when the current tenant's plan lacks this flag.
	Feature string `json:"-"`
	// When, if set, hides the item unless it reports true, for a page this
	// install may not offer (contacting the platform with tenancy off).
	When func(ctx context.Context) bool `json:"-"`
	// Section is a non-clickable sidebar heading (Content, Access, …).
	Section string `json:"section,omitempty"`
	// Group nests the item under a collapsible parent with this title (API, System).
	Group string `json:"group,omitempty"`
	// Account hides the item from the sidebar; it stays in menus for the
	// command palette, page title, and the account footer (Profile).
	Account bool `json:"account,omitempty"`
	// Order sorts menus across modules. Bands: 100 overview, 200 content,
	// 300 config, 400 people, 500 integrations, 600 audit, 700 billing, 900 personal.
	Order int `json:"-"`
}

// Role is a default role a module seeds in a console.
type Role struct {
	Slug        string
	Name        string
	Description string
}

// Console is everything a module adds to one console.
type Console struct {
	Roles       []Role
	Permissions []Permission
	Menus       []MenuItem
	Migrations  []db.Migration
	// Routes registers the console's pages. Their paths, like the Hrefs of
	// Menus, leave out the console's prefix (/admin or /platform).
	Routes func(route *routing.Router)
	// API registers the module's /api/v1 routes for this console only; the
	// router has already authenticated the token and checked the console scope.
	API func(route *routing.Router)
	// Public registers pages anyone may open on the tenant's domain (pay page,
	// public APIs): no sign-in, limited per visitor IP, outside the IP allowlist
	// and the operation log. Give them a path prefix of the module's own and
	// "public." route names. Tenant console only.
	Public func(route *routing.Router)
	// PublicAPI registers /api/public/v1 routes on the same terms. They need
	// no token and don't count toward the plan's API quota. Tenant console only.
	PublicAPI func(route *routing.Router)
	// Sitemap lists the module's public pages for search engines, newest
	// first; nothing while its feature is off. Tenant console only.
	Sitemap func(ctx context.Context) ([]SitemapEntry, error)
	// WebhookEvents names the outgoing webhook events the module publishes.
	WebhookEvents []string
	// Notifications are the notification event keys the module sends in this
	// console; users choose how to receive each one.
	Notifications []string
	// Sections are parts the module adds to this console's pages.
	Sections []Section
	// Checks are self-checks the module adds to the console's system check.
	Checks []Check
	// GroupAlerts are the alert types (notification event keys) the module
	// posts to group chats in this console, through actions.Notify*Group.
	GroupAlerts []string
}

type Module struct {
	Name     string
	Tenant   Console
	Platform Console
	// SharedAPI registers /api/v1 routes served in every console. API paths
	// carry no console prefix, so a route both consoles need is registered
	// once here rather than in each Console.API.
	SharedAPI func(route *routing.Router)
	// SharedPublic registers public pages served on every console's host, on
	// the terms of Console.Public: the host picks the console, so a page both
	// consoles offer is registered once, here.
	SharedPublic func(route *routing.Router)
	// Channels authorizes the module's private and presence broadcast
	// channels, beside the app's own in routes/channels.go.
	Channels func(channel *routing.Channels)
	// GuestRoutes registers pages and posts for people who are signed out, on
	// either console's host: another way to sign in, such as an SMS code. They
	// sit beside /login, so signed-in users are sent home and the IP
	// allowlist applies.
	GuestRoutes func(route *routing.Router)
	// Features are the plan entitlements the module gates its tenant pages,
	// API routes and menus behind.
	Features []Feature
	// Limits are the numbers tenant plans cap for the module.
	Limits []Limit
	// APIScopes are the scopes API client keys use for the module's routes.
	APIScopes []APIScope
	// Demo seeds sample data for local development; it never runs when provisioning a tenant.
	Demo func(ctx context.Context) error
	// Listeners are the module's event listeners, added to listeners.All at
	// boot (a feature module's code can't be imported by that package).
	Listeners []laravel.Listener
	// WebMiddleware runs on every web request after staff auth loads and
	// before Inertia shares props (visitor sessions, request-scoped loaders).
	// Prefer this over editing bootstrap/app.go for each feature module.
	WebMiddleware []web.Middleware
	// Share merges into the Inertia shared props for every page. Return only
	// keys this module owns (e.g. member_auth); bootstrap merges them in.
	Share func(r *web.Request) (inertia.Props, error)
	// Jobs are queued job types the module owns. bootstrap merges them into
	// the app job list (and tenancy.CheckJobs) so feature modules need not
	// edit jobs.All or scopedJobs.
	Jobs []any
	// Schedule is cron work the platform console lists; commands.Tasks merges it.
	Schedule []ScheduledTask
	// TenantSchedules are per-tenant timed jobs. commands.Tasks expands each
	// into a sharded enqueue on the cadence in Every (see docs/tenancy.md).
	TenantSchedules []TenantSchedule
	// CSRFExcept lists path patterns skipped by ValidateCSRFToken (signed
	// provider callbacks registered on OpenWeb).
	CSRFExcept []string
	// OpenWeb registers web routes before the IP allowlist (and outside
	// auth): provider webhooks that still need the web middleware stack
	// (tenancy.Resolve). Prefer Bare health-style routes only when no tenant
	// binding is required — put those in routes.Bare, not here.
	OpenWeb func(route *routing.Router)

	// Packages builds the framework packages the module installs: a plugin's
	// package (docs/plugins.md).
	Packages func() []laravel.Package
	// Configure changes the framework's configuration before it is final,
	// such as adding a storage disk: a package's Register can't, because
	// the configuration is already final by then.
	Configure func(cfg *config.Config, env *config.Env)
	// GroupChannels, LoginProviders, WorkspaceMail, PlatformMail,
	// PaymentProviders, PhoneCodes and MemberPush are hooks a plugin's module fills in;
	// see hooks.go.
	GroupChannels    []GroupChannel
	LoginProviders   []LoginProvider
	WorkspaceMail    WorkspaceMail
	PlatformMail     PlatformMail
	PaymentProviders []PaymentProvider
	PhoneCodes       *PhoneCodes
	MemberPush       *MemberPush
}

func (m Module) console(scope Scope) Console {
	if scope == Platform {
		return m.Platform
	}
	return m.Tenant
}

var registered []Module

// Register adds modules in the order their menus should appear.
func Register(modules ...Module) {
	for _, m := range modules {
		if slices.ContainsFunc(registered, func(r Module) bool { return r.Name == m.Name }) {
			panic(fmt.Sprintf("module: %q registered twice", m.Name))
		}
		checkHooks(m)
		if err := CheckTenantSchedules(append(TenantSchedules(), m.TenantSchedules...)); err != nil {
			panic(err)
		}
		registered = append(registered, m)
	}
}

func All() []Module {
	return slices.Clone(registered)
}

func Permissions(ctx context.Context, scope Scope) []Permission {
	var all []Permission
	for _, m := range registered {
		for _, p := range m.console(scope).Permissions {
			if p.When == nil || p.When(ctx) {
				all = append(all, p)
			}
		}
	}
	return all
}

func PermissionSlugs(ctx context.Context, scope Scope) []string {
	var slugs []string
	for _, p := range Permissions(ctx, scope) {
		slugs = append(slugs, p.Slug)
	}
	return slugs
}

func Roles(scope Scope) []Role {
	var all []Role
	for _, m := range registered {
		all = append(all, m.console(scope).Roles...)
	}
	return all
}

func Listeners() []laravel.Listener {
	var all []laravel.Listener
	for _, m := range registered {
		all = append(all, m.Listeners...)
	}
	return all
}

// WebMiddleware returns every registered module's web middleware in register order.
func WebMiddleware() []web.Middleware {
	var all []web.Middleware
	for _, m := range registered {
		all = append(all, m.WebMiddleware...)
	}
	return all
}

// Share merges every module's Inertia shared props.
func Share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{}
	for _, m := range registered {
		if m.Share == nil {
			continue
		}
		part, err := m.Share(r)
		if err != nil {
			return nil, err
		}
		maps.Copy(props, part)
	}
	return props, nil
}

// Jobs returns every registered module's queued job types in register order.
func Jobs() []any {
	var all []any
	for _, m := range registered {
		all = append(all, m.Jobs...)
	}
	return all
}

// CSRFExcept returns every module's CSRF exception patterns.
func CSRFExcept() []string {
	var all []string
	for _, m := range registered {
		all = append(all, m.CSRFExcept...)
	}
	return all
}

// MountOpenWeb registers every module's open web routes (provider callbacks).
func MountOpenWeb(route *routing.Router) {
	for _, m := range registered {
		if m.OpenWeb != nil {
			m.OpenWeb(route)
		}
	}
}

func Features() []Feature {
	var all []Feature
	for _, m := range registered {
		all = append(all, m.Features...)
	}
	return all
}

func Limits() []Limit {
	var all []Limit
	for _, m := range registered {
		all = append(all, m.Limits...)
	}
	return all
}

func APIScopes() []APIScope {
	var all []APIScope
	for _, m := range registered {
		all = append(all, m.APIScopes...)
	}
	return all
}

func Notifications(scope Scope) []string {
	var all []string
	for _, m := range registered {
		all = append(all, m.console(scope).Notifications...)
	}
	return all
}

// Menus returns the console's menus in order, their Hrefs as full paths.
func Menus(scope Scope) []MenuItem {
	var all []MenuItem
	for _, m := range registered {
		all = append(all, m.console(scope).Menus...)
	}
	for i := range all {
		all[i].Href = scope.Path(all[i].Href)
	}
	slices.SortStableFunc(all, func(a, b MenuItem) int {
		return a.Order - b.Order
	})
	return all
}

func WebhookEvents(scope Scope) []string {
	var all []string
	for _, m := range registered {
		all = append(all, m.console(scope).WebhookEvents...)
	}
	return all
}

func Migrations(scope Scope) []db.Migration {
	var all []db.Migration
	for _, m := range registered {
		all = append(all, m.console(scope).Migrations...)
	}
	return all
}

// Mount registers every module's routes for scope on route, under the
// console's prefix.
func Mount(route *routing.Router, scope Scope) {
	route = route.Prefix(scope.Path(""))
	for _, m := range registered {
		if routes := m.console(scope).Routes; routes != nil {
			routes(route)
		}
	}
}

// MountAPI registers every module's API routes for scope on route.
func MountAPI(route *routing.Router, scope Scope) {
	for _, m := range registered {
		if routes := m.console(scope).API; routes != nil {
			routes(route)
		}
	}
}

// MountPublic registers every module's public tenant pages.
func MountPublic(route *routing.Router) {
	for _, m := range registered {
		if m.Tenant.Public != nil {
			m.Tenant.Public(route)
		}
	}
}

// SitemapEntry is a public page, by its path on the visitors' host.
type SitemapEntry struct {
	Path      string
	UpdatedAt time.Time
}

// Sitemap returns every module's public pages for ctx's tenant.
func Sitemap(ctx context.Context) ([]SitemapEntry, error) {
	var all []SitemapEntry
	for _, m := range registered {
		if m.Tenant.Sitemap == nil {
			continue
		}
		entries, err := m.Tenant.Sitemap(ctx)
		if err != nil {
			return nil, err
		}
		all = append(all, entries...)
	}
	return all, nil
}

// MountChannels registers every module's broadcast channel authorizations.
func MountChannels(channel *routing.Channels) {
	for _, m := range registered {
		if m.Channels != nil {
			m.Channels(channel)
		}
	}
}

// MountSharedPublic registers every module's public pages served in every
// console.
func MountSharedPublic(route *routing.Router) {
	for _, m := range registered {
		if m.SharedPublic != nil {
			m.SharedPublic(route)
		}
	}
}

// MountPublicAPI registers every module's public tenant API routes.
func MountPublicAPI(route *routing.Router) {
	for _, m := range registered {
		if m.Tenant.PublicAPI != nil {
			m.Tenant.PublicAPI(route)
		}
	}
}

// MountGuest registers every module's routes for signed-out visitors.
func MountGuest(route *routing.Router) {
	for _, m := range registered {
		if m.GuestRoutes != nil {
			m.GuestRoutes(route)
		}
	}
}

// MountSharedAPI registers every module's console-independent API routes.
func MountSharedAPI(route *routing.Router) {
	for _, m := range registered {
		if m.SharedAPI != nil {
			m.SharedAPI(route)
		}
	}
}
