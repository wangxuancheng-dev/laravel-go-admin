// Package prodguard refuses unsafe production configuration at boot.
package prodguard

import (
	"fmt"
	"strings"

	"go.laravel.com/config"

	"app/internal/captcha"
)

// Check returns a non-nil error when APP_ENV=production and critical defaults
// would silently weaken tenancy, sessions, or security.
func Check(env *config.Env) error {
	if env == nil {
		return nil
	}
	appEnv := strings.ToLower(strings.TrimSpace(env.String("APP_ENV", "local")))
	if appEnv != "production" && appEnv != "prod" {
		return nil
	}

	var problems []string
	if env.Bool("APP_DEBUG", false) {
		problems = append(problems, "APP_DEBUG must be false in production")
	}
	if strings.TrimSpace(env.String("APP_KEY", "")) == "" {
		problems = append(problems, "APP_KEY must be set in production")
	}

	cache := strings.ToLower(strings.TrimSpace(env.String("CACHE_STORE", "database")))
	switch cache {
	case "file", "array", "memory":
		problems = append(problems, "CACHE_STORE="+cache+" is not safe for multi-process production (use database or redis)")
	}

	session := strings.ToLower(strings.TrimSpace(env.String("SESSION_DRIVER", "database")))
	switch session {
	case "array", "memory", "cookie":
		problems = append(problems, "SESSION_DRIVER="+session+" is not safe for multi-process production (use database or redis)")
	}

	if problem := captcha.ConfigFromEnv(env).Problem(); problem != "" {
		problems = append(problems, problem)
	}

	if env.Bool("TENANCY_ENABLED", false) {
		host := strings.TrimSpace(env.String("PLATFORM_HOST", ""))
		base := strings.TrimSpace(env.String("TENANCY_BASE_DOMAIN", ""))
		if host == "" || base == "" {
			problems = append(problems, "TENANCY_ENABLED requires PLATFORM_HOST and TENANCY_BASE_DOMAIN")
		}
	}

	if strings.TrimSpace(env.String("METRICS_TOKEN", "")) == "" {
		problems = append(problems, "METRICS_TOKEN must be set in production so /metrics is not open")
	}

	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("production configuration:\n  - %s", strings.Join(problems, "\n  - "))
}
