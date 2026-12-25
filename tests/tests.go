package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":                 "testing",
			"APP_DEBUG":               "true",
			"APP_NAME":                "Laravel Go Admin",
			"APP_URL":                 "http://localhost",
			"AUTH_REQUIRE_TWO_FACTOR": "false",
			"BCRYPT_ROUNDS":           "4",
			"BROADCAST_CONNECTION":    "discard",
			"CACHE_STORE":             "memory",
			// On by default in the app; tests that cover it turn it back on.
			"CAPTCHA_DRIVER": "off",
			// Each client gets its own in-memory SQLite database, so tests don't
			// need .env (absent in CI). Postgres tenants are covered separately
			// through TEST_TENANT_POSTGRES_URL.
			"DATABASE_URL":      "sqlite::memory:",
			"FEATURE_STORE":     "memory",
			"FILES_DISK":        "",
			"INERTIA_SSR":       "false",
			"MAIL_MAILER":       "log",
			"CLIENT_IP_TOKEN":   "",
			"METRICS_TOKEN":     "",
			"OTEL_SDK_DISABLED": "true",
			"PUBLIC_FILES_DISK": "",
			"QUEUE_CONNECTION":  "sync",
			"SEARCH_ENGINE":     "database",
			"SESSION_DRIVER":    "memory",
			"SMS_SENDER":        "log",
			// Tests pick tenancy per test (tenancyOn), never from the developer's .env.
			"TENANCY_ENABLED":     "false",
			"PLATFORM_HOST":       "",
			"CONSOLE_HOSTS":       "",
			"PUBLIC_HOSTS":        "",
			"TENANCY_BASE_DOMAIN": "",
			"TENANCY_STORAGE":     "",
			"TENANT_BACKUP_DISK":  "",
			"TENANT_BACKUP_DAILY": "false",
			"WORKFLOW_STORE":      "memory",
			// Bot API base only; chats live in Settings. Clear a developer
			// .env relay so plugin tests hit the default Telegram host.
			"TELEGRAM_API_URL": "",
			// Tests that need a private mail server turn it on with privateMailServers.
			"WORKSPACE_MAIL_PRIVATE_SERVERS": "false",
		}),
		laraveltest.RefreshDatabase,
		// Uploads, exports and imports go to a temporary directory per test,
		// never into the project's storage/.
		laraveltest.FakeDisk("local", "public"),
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
