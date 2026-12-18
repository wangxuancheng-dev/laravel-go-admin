package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"

	"app/internal/captcha"
	"app/internal/features"
	"app/internal/quota"
	"app/internal/tenancy"
)

type Services struct {
	captcha captcha.Config
	tenancy tenancy.Config
	pool    *tenancy.Pool
	plans   *features.Cache
	limits  *quota.Cache
	env     *config.Env
	// socialLogins are providers registered by packages with env credentials
	// (e.g. Feishu SocialProvider). Platform Settings apps are listed at
	// request time via module.LoginProvider.Platform.
	socialLogins []string
	// privateMailServers lets workspaces send through servers on private
	// addresses, for installs whose mail relay is on their own network.
	privateMailServers bool
	requireTwoFactor   bool
	metricsToken       string
	clientIPToken      string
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
			plans:              &features.Cache{},
			limits:             &quota.Cache{},
			env:                env,
			privateMailServers: env.Bool("WORKSPACE_MAIL_PRIVATE_SERVERS", false),
			requireTwoFactor:   env.Bool("AUTH_REQUIRE_TWO_FACTOR", false),
			metricsToken:       env.String("METRICS_TOKEN", ""),
			clientIPToken:      env.String("CLIENT_IP_TOKEN", ""),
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

// MetricsToken is the bearer token /metrics requires (METRICS_TOKEN). Empty is
// allowed outside production; prodguard refuses an empty token in production.
func (s *Services) MetricsToken() string { return s.metricsToken }

// ClientIPToken gates GET /client-ip (CLIENT_IP_TOKEN). Empty disables the route.
func (s *Services) ClientIPToken() string { return s.clientIPToken }

// TenancyConfig and TenantPool implement tenancy.Runtime.
func (s *Services) TenancyConfig() tenancy.Config { return s.tenancy }
func (s *Services) TenantPool() *tenancy.Pool     { return s.pool }

// PlanCache implements features.Runtime and LimitCache quota.Runtime.
func (s *Services) PlanCache() *features.Cache { return s.plans }
func (s *Services) LimitCache() *quota.Cache   { return s.limits }

// SocialLogins lists the social login providers that installed packages
// registered and have credentials for.
func (s *Services) SocialLogins() []string { return s.socialLogins }

// Env is the install environment the application started with (for Settings
// fallbacks such as platform social login).
func (s *Services) Env() *config.Env { return s.env }

// PrivateMailServers reports whether a workspace's own mail server may be on
// a private address (WORKSPACE_MAIL_PRIVATE_SERVERS).
func (s *Services) PrivateMailServers() bool { return s.privateMailServers }
