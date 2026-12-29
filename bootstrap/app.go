package bootstrap

import (
	"maps"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/notification"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/actions/servers"
	"app/authz"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/preferences"
	"app/handlers/profile"
	"app/handlers/sociallogin"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/inappnotify"
	"app/internal/loginsec"
	"app/internal/metrics"
	"app/internal/module"
	_ "app/internal/oplogcfg"
	"app/internal/prodguard"
	"app/internal/pwned"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/jobs"
	"app/lang"
	"app/listeners"
	"app/mails"
	appmw "app/middleware"
	"app/models"
	"app/modules/alipay"
	"app/modules/announcements"
	"app/modules/appbuilds"
	"app/modules/approvals"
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
	"app/modules/oidc"
	"app/modules/orders"
	"app/modules/oss"
	"app/modules/payments"
	"app/modules/platform"
	"app/modules/privacy"
	"app/modules/push"
	"app/modules/sentry"
	"app/modules/settings"
	"app/modules/sms"
	"app/modules/smtp"
	"app/modules/stripe"
	"app/modules/support"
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
		appbuilds.Module,
		articles.Module,
		announcements.Module,
		tasks.Module,
		media.Module,
		approvals.Module,
		privacy.Module,
		payments.Module,
		orders.Module,
		members.Module,
		wallet.Module,
		dictionaries.Module,
		settings.Module,
		billing.Module,
		support.Module,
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
		push.Module,
		sms.Module,
		stripe.Module,
		wechatpay.Module,
		alipay.Module,
		gopay.Module,
		sentry.Module,
	)
}

func Options() laravel.Options {
	packages := module.Packages()

	// Captured in Configure (which sees .env / test Env) before Middleware runs.
	var trustedProxies []string

	return laravel.Options{
		Packages:             packages,
		Password:             rule.Password.Min(8).Letters().MixedCase().Numbers(),
		Users:                []laravel.UserProvider{laravel.Users[models.User](models.Users{})},
		NotificationChannels: []notification.Channel{inappnotify.Channel},
		Errors:               web.Errors{Render: translateErrors},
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
			m.TrustedProxies = trustedProxies
			for i, mw := range m.Global {
				if _, ok := mw.(middleware.TrustHosts); ok {
					m.Global[i] = tenancy.TrustHosts{}
				}
			}
			// Global, because static files skip the Web and API groups.
			m.Global.Prepend(appmw.CacheControl{})
			// Modules list signed callback paths on CSRFExcept (no session token).
			except := module.CSRFExcept()
			if except == nil {
				except = []string{}
			}
			m.Replace(middleware.ValidateCSRFToken{Except: except})
			// locale is set from JS; keep it readable without APP_KEY decryption.
			m.Replace(middleware.EncryptCookies{Except: []string{i18n.CookieName}})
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
				appmw.Locale{Workspace: true},
				auth.Session[models.User]{},
				tenancy.GuardSession{},
				appmw.EndRevokedSessions{},
				appmw.EndAgedSessions{},
				appmw.EndSignedOutDevices{},
				appmw.RememberDevices{},
				authz.LoadUser{},
			)
			m.Web.Append(module.WebMiddleware()...)
			m.Web.Append(
				appmw.LogContext{},
				appmw.TrackActivity{},
				appmw.UserLocale{},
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
				appmw.Locale{},
				appmw.LogContext{},
			)
		},
		Views:        resources.Views,
		Translations: lang.Files,

		Drivers:    tenancy.Drivers,
		Migrations: migrations.All(),
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Ticks:     append([]laravel.Tick{metrics.Tick}, servers.Ticks...),
		Listeners: append(append(slices.Clone(listeners.All), module.Listeners()...), metrics.Listeners()...),
		Jobs:      scopedJobs(),
		Workflows: workflows.All,

		Services: laravel.BuildServices(services.New(packages)),
	}
}

// scopedJobs refuses to boot with a job that doesn't bind a tenant or the
// platform first: an unbound job would run against whichever database the
// worker happened to start with. Module jobs come from Module.Jobs.
func scopedJobs() []any {
	all := append(slices.Clone(jobs.All), module.Jobs()...)
	if err := tenancy.CheckJobs(all); err != nil {
		panic(err)
	}
	if err := module.CheckTenantSchedules(module.TenantSchedules()); err != nil {
		panic(err)
	}
	return all
}

func share(r *web.Request) (inertia.Props, error) {
	scope := tenancy.ScopeOf(r)
	props := inertia.Props{
		// Defaults; settings.Share overwrites name/logo_url, payments.Share currencies.
		"name":     config.From(r).App.Name,
		"logo_url": "",
		"locale":   string(i18n.LocaleOf(r)),
		"console":  scope,
		"base":     tenancy.Path(r, ""),
		// Demo credentials only match the single-DB / platform seed; tenant
		// hosts have their own owners, so the hint would be wrong there.
		"demo": config.From(r).App.Env == config.Local &&
			(!tenancy.Enabled(r) || scope == module.Platform),
		"max_offset_rows":      queryutil.MaxOffsetRows,
		"menus":                []module.MenuItem{},
		"unread_notifications": 0,
		"auth":                 map[string]any{"user": nil, "permissions": []string{}},
		"user_preferences":     map[string]string{"theme": "", "accent": "", "timezone": ""},
	}
	shared, err := module.Share(r)
	if err != nil {
		return nil, err
	}
	maps.Copy(props, shared)

	// accent is the colour the page wears: the workspace's brand colour, or
	// the user's own pick. app.html writes it onto <html> for the first paint.
	props["accent"] = props["brand_color"]

	// Staff see the site as visitors do, without their console's menus and account.
	user := authz.User(r)
	if user == nil || !tenancy.InConsole(r) {
		return props, nil
	}
	props["user_preferences"] = map[string]string{
		"theme":    deref(user.Theme),
		"accent":   deref(user.Accent),
		"timezone": deref(user.Timezone),
	}
	switch accent := deref(user.Accent); accent {
	case "":
	case preferences.Neutral:
		props["accent"] = ""
	default:
		props["accent"] = accent
	}

	var menus []module.MenuItem
	for _, item := range module.Menus(scope) {
		if item.Feature != "" && !features.Enabled(r, item.Feature) || item.When != nil && !item.When(r) {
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
	if at, ok := actions.SignedInAt(r); ok {
		until := at.Add(loginsec.SessionMaxAge(r))
		props["sign_in"] = map[string]any{
			"aged":  actions.SignInAged(r),
			"until": until.UnixMilli(),
			"ends":  until.Add(loginsec.SessionGrace).UnixMilli(),
		}
	}
	if impersonating := r.Session().Get("impersonating"); impersonating != nil {
		props["impersonating"] = impersonating
	}
	return props, nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// translateErrors puts hand-built field errors and auth.Deny messages into the
// request's language and leaves rendering to Laravel.
func translateErrors(r *web.Request, err error) *web.Response {
	i18n.TranslateError(r, err)
	return nil
}
