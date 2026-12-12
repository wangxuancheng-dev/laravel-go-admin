package bootstrap

import (
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/notification"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/profile"
	"app/handlers/sociallogin"
	"app/internal/features"
	"app/internal/inappnotify"
	"app/internal/metrics"
	"app/internal/module"
	_ "app/internal/oplogcfg"
	"app/internal/prodguard"
	"app/internal/pwned"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/jobs"
	"app/listeners"
	"app/mails"
	appmw "app/middleware"
	"app/models"
	"app/modules/alipay"
	"app/modules/announcements"
	"app/modules/articles"
	"app/modules/billing"
	"app/modules/core"
	"app/modules/cos"
	"app/modules/dictionaries"
	"app/modules/dingtalk"
	"app/modules/feishu"
	"app/modules/gopay"
	"app/modules/media"
	"app/modules/members"
	"app/modules/ocean"
	"app/modules/oidc"
	"app/modules/orders"
	"app/modules/oss"
	"app/modules/payments"
	"app/modules/platform"
	"app/modules/sentry"
	"app/modules/settings"
	"app/modules/sms"
	"app/modules/smtp"
	"app/modules/stripe"
	"app/modules/tasks"
	"app/modules/telegram"
	"app/modules/wallet"
	"app/modules/wechatpay"
	"app/modules/wecom"
	"app/resources"
	"app/routes"
	"app/services"
	"app/workflows"
)

// Modules are registered for boot order; menu display order uses MenuItem.Order.
func init() {
	module.Register(
		platform.Module,
		core.Module,
		articles.Module,
		announcements.Module,
		tasks.Module,
		media.Module,
		payments.Module,
		orders.Module,
		members.Module,
		wallet.Module,
		dictionaries.Module,
		settings.Module,
		billing.Module,
		// Plugins (docs/plugins.md): remove a line, and the plugin's
		// directories, to uninstall one.
		smtp.Module,
		feishu.Module,
		dingtalk.Module,
		wecom.Module,
		oidc.Module,
		oss.Module,
		cos.Module,
		telegram.Module,
		sms.Module,
		stripe.Module,
		wechatpay.Module,
		alipay.Module,
		ocean.Module,
		gopay.Module,
		sentry.Module,
	)
}

func Options() laravel.Options {
	packages := module.Packages()

	// Captured in Configure (which sees .env / test Env) before Middleware runs.
	// os.Getenv alone misses .env until App.Run exports it — too late for Proxies.
	var trustedProxies []string

	return laravel.Options{
		Packages:             packages,
		Password:             rule.Password.Min(8).Letters().MixedCase().Numbers(),
		Users:                []laravel.UserProvider{laravel.Users[models.User](models.Users{})},
		NotificationChannels: []notification.Channel{inappnotify.Channel},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Bare:     routes.Bare,
			Health:   "/up",
		},
		Configure: func(cfg *config.Config, env *config.Env) {
			if env == nil {
				return
			}
			module.Configure(cfg, env)
			trustedProxies = appmw.ParseTrustedProxies(env.String("TRUSTED_PROXIES", ""))
			pwned.ApplyEnv(env)
		},
		Register: func(app *laravel.Registrar) error {
			if err := prodguard.Check(app.Env()); err != nil {
				return err
			}
			if err := module.CheckOperatorGroups(app.Env()); err != nil {
				return err
			}
			// Read OIDC from config.Env so .env works without recompiling / without
			// relying on App.Run's late os.Setenv export.
			if name, provider, ok := sociallogin.OIDCProviderFrom(app.Env()); ok {
				app.SocialProvider(name, provider)
			}
			app.Mailer(mails.WorkspaceMailer, mails.Workspace{})
			app.Mailer(mails.PlatformConsoleMailer, mails.Platform{})
			return nil
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Behind nginx/ALB: TRUSTED_PROXIES so r.IP() and HTTPS cookies use
			// X-Forwarded-* from those peers only (comma-separated CIDRs, or *).
			m.Proxies = trustedProxies
			for i, mw := range m.Global {
				if _, ok := mw.(middleware.TrustHosts); ok {
					m.Global[i] = tenancy.TrustHosts{}
				}
			}
			// Payment providers sign their callbacks; they have no session or CSRF token.
			m.Replace(middleware.ValidateCSRFToken{Except: []string{
				"stripe/webhook",
				"payments/*/notify",
				"payments/*/payout/notify",
				"payments/*/payout/confirm",
			}})
			for i, mw := range m.Web {
				if start, ok := mw.(middleware.StartSession); ok && start.Store != nil {
					m.Web[i] = middleware.StartSession{Store: tenancy.Sessions{Store: start.Store}}
				}
			}
			// Resolve runs before StartSession so sessions are indexed per tenant.
			m.Web.Prepend(tenancy.Resolve{})
			m.Web.Prepend(metrics.Requests{})
			m.Web.Append(
				appmw.SecurityHeaders{},
				auth.Session[models.User]{},
				tenancy.GuardSession{},
				appmw.EndRevokedSessions{},
				appmw.EndAgedSessions{},
				authz.LoadUser{},
				members.LoadSession{},
				appmw.LogContext{},
				appmw.TrackActivity{},
				inertia.Middleware{
					Share:          share,
					ErrorPage:      "Error",
					EncryptHistory: true,
				},
			)
			m.API.Prepend(metrics.Requests{})
			m.API.Append(
				appmw.SecurityHeaders{},
				tenancy.Resolve{},
				appmw.LogContext{},
			)
		},
		Views: resources.Views,

		Drivers:    tenancy.Drivers,
		Migrations: migrations.All(),
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Ticks:     []laravel.Tick{metrics.Tick},
		Listeners: append(append(slices.Clone(listeners.All), module.Listeners()...), metrics.Listeners()...),
		Jobs:      scopedJobs(),
		Workflows: workflows.All,

		Services: laravel.BuildServices(services.New(packages)),
	}
}

// scopedJobs refuses to boot with a job that doesn't bind a tenant or the
// platform first: an unbound job would run against whichever database the
// worker happened to start with. Feature modules' jobs are listed here, since
// the jobs package may not import them.
func scopedJobs() []any {
	all := append(slices.Clone(jobs.All), announcements.Broadcast{})
	if err := tenancy.CheckJobs(all); err != nil {
		panic(err)
	}
	return all
}

func share(r *web.Request) (inertia.Props, error) {
	scope := tenancy.ScopeOf(r)
	props := inertia.Props{
		"name":     consoleName(r, scope),
		"logo_url": consoleLogoURL(r, scope),
		"console":  scope,
		"base":     tenancy.Path(r, ""),
		// Demo credentials only match the single-DB / platform seed; tenant
		// hosts have their own owners, so the hint would be wrong there.
		"demo": config.From(r).App.Env == config.Local &&
			(!tenancy.Enabled(r) || scope == module.Platform),
		"max_offset_rows":      queryutil.MaxOffsetRows,
		"currencies":           payments.Currencies(),
		"menus":                []module.MenuItem{},
		"unread_notifications": 0,
		"auth":                 map[string]any{"user": nil, "permissions": []string{}},
		"member_auth":          map[string]any{"member": nil},
	}
	if m := members.Current(r); m != nil {
		props["member_auth"] = map[string]any{
			"member": map[string]any{
				"id": m.ID, "name": m.Name, "email": m.Email,
			},
		}
	}

	user := authz.User(r)
	if user == nil {
		return props, nil
	}

	var menus []module.MenuItem
	for _, item := range module.Menus(scope) {
		if item.Feature != "" && !features.Enabled(r, item.Feature) {
			continue
		}
		if item.Permission == "" || user.HasPermission(item.Permission) {
			menus = append(menus, item)
		}
	}
	props["menus"] = menus
	unread, _ := actions.UnreadNotificationCount(r, user.ID)
	props["unread_notifications"] = unread
	props["auth"] = map[string]any{
		"user": map[string]any{
			"id":         user.ID,
			"name":       user.Name,
			"email":      user.Email,
			"avatar_url": profile.AvatarURL(r, user.Avatar),
		},
		"is_admin":    user.IsAdmin(),
		"permissions": user.PermissionSlugs(),
	}
	if impersonating := r.Session().Get("impersonating"); impersonating != nil {
		props["impersonating"] = impersonating
	}
	return props, nil
}

// consoleName prefers the tenant workspace site name; platform stays on APP_NAME.
func consoleName(r *web.Request, scope module.Scope) string {
	fallback := config.From(r).App.Name
	if scope != module.Tenant {
		return fallback
	}
	site, err := settings.Get(r, settings.KeySiteName, "")
	if err != nil {
		return fallback
	}
	if site = strings.TrimSpace(site); site != "" {
		return site
	}
	return fallback
}

// consoleLogoURL is the tenant workspace logo; platform has none.
func consoleLogoURL(r *web.Request, scope module.Scope) string {
	if scope != module.Tenant {
		return ""
	}
	return settings.LogoURL(r)
}
