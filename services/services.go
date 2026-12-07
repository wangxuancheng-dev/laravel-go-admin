package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"

	"app/internal/captcha"
	"app/internal/module"
	"app/internal/tenancy"
)

type Services struct {
	captcha      captcha.Config
	tenancy      tenancy.Config
	pool         *tenancy.Pool
	socialLogins []string
	// operatorGroups are the operators' group chats, by notification channel.
	operatorGroups map[string]module.GroupRoutes
	// platformLogins are the env apps of providers a module runs itself
	// (module.LoginProvider.Platform), by provider.
	platformLogins map[string]*module.WorkspaceLogin
	// privateMailServers lets workspaces send through servers on private
	// addresses, for installs whose mail relay is on their own network.
	privateMailServers bool
	requireTwoFactor   bool
	metricsToken       string
}

// socialLoginPackage is an installed package that adds social login
// providers, such as plugins/feishu. Plugins can't import the app, so they
// match this by method alone.
type socialLoginPackage interface {
	SocialLogins(env *config.Env) []social.Provider
}

// New builds the services of an application with the installed packages.
func New(packages []laravel.Package) func(env *config.Env, app *laravel.App) Services {
	return func(env *config.Env, app *laravel.App) Services {
		cfg := tenancy.ConfigFromEnv(env)
		s := Services{
			captcha:            captcha.ConfigFromEnv(env),
			tenancy:            cfg,
			pool:               tenancy.NewPool(cfg.MaxConnections),
			operatorGroups:     map[string]module.GroupRoutes{},
			platformLogins:     map[string]*module.WorkspaceLogin{},
			privateMailServers: env.Bool("WORKSPACE_MAIL_PRIVATE_SERVERS", false),
			requireTwoFactor:   env.Bool("AUTH_REQUIRE_TWO_FACTOR", false),
			metricsToken:       env.String("METRICS_TOKEN", ""),
		}
		for _, channel := range module.GroupChannels() {
			if channel.Operators != nil {
				s.operatorGroups[channel.Channel] = channel.Operators(env)
			}
		}
		for _, hook := range module.LoginProviders() {
			if hook.Platform == nil {
				continue
			}
			for _, provider := range hook.Providers {
				if login := hook.Platform(env, provider); login != nil {
					s.platformLogins[provider] = login
				}
			}
		}
		for _, p := range packages {
			if offers, ok := p.(socialLoginPackage); ok {
				for _, provider := range offers.SocialLogins(env) {
					s.socialLogins = append(s.socialLogins, string(provider))
				}
			}
		}
		return s
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// Captcha is the sign-in and sign-up captcha, from CAPTCHA_* (on by default).
func (s *Services) Captcha() captcha.Config { return s.captcha }

// RequireTwoFactor reports whether every account must have two-factor
// authentication before it can use a console (AUTH_REQUIRE_TWO_FACTOR).
func (s *Services) RequireTwoFactor() bool { return s.requireTwoFactor }

// MetricsToken is the bearer token /metrics requires (METRICS_TOKEN); empty
// leaves the endpoint open.
func (s *Services) MetricsToken() string { return s.metricsToken }

// TenancyConfig and TenantPool implement tenancy.Runtime.
func (s *Services) TenancyConfig() tenancy.Config { return s.tenancy }
func (s *Services) TenantPool() *tenancy.Pool     { return s.pool }

// SocialLogins lists the social login providers that installed packages
// registered and have credentials for.
func (s *Services) SocialLogins() []string { return s.socialLogins }

// PlatformLogin returns the env app a module runs for provider on the
// platform console, or nil.
func (s *Services) PlatformLogin(provider string) *module.WorkspaceLogin {
	return s.platformLogins[provider]
}

// OperatorGroups are the platform operators' group chats configured in env,
// by notification channel.
func (s *Services) OperatorGroups() map[string]module.GroupRoutes { return s.operatorGroups }

// PrivateMailServers reports whether a workspace's own mail server may be on
// a private address (WORKSPACE_MAIL_PRIVATE_SERVERS).
func (s *Services) PrivateMailServers() bool { return s.privateMailServers }
