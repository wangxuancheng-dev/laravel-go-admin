package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/tenancy"
)

type Services struct {
	tenancy tenancy.Config
	pool    *tenancy.Pool
}

func New(env *config.Env, app *laravel.App) Services {
	cfg := tenancy.ConfigFromEnv(env)
	return Services{tenancy: cfg, pool: tenancy.NewPool(cfg.MaxConnections)}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// TenancyConfig and TenantPool implement tenancy.Runtime.
func (s *Services) TenancyConfig() tenancy.Config { return s.tenancy }
func (s *Services) TenantPool() *tenancy.Pool     { return s.pool }
