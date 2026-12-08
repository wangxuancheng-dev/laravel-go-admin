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
			"TENANCY_BASE_DOMAIN": "",
			"TENANCY_STORAGE":     "",
			"TENANT_BACKUP_DISK":  "",
			"TENANT_BACKUP_DAILY": "false",
			"WORKFLOW_STORE":      "memory",
			// Operator group alerts: clear developer .env so plugin bot tests
			// only see the webhooks they set themselves.
			"DINGTALK_BOT_WEBHOOK":  "",
			"DINGTALK_BOT_SECRET":   "",
			"DINGTALK_BOT_WEBHOOKS": "",
			"DINGTALK_BOT_SECRETS":  "",
			"FEISHU_BOT_WEBHOOK":    "",
			"FEISHU_BOT_SECRET":     "",
			"FEISHU_BOT_WEBHOOKS":   "",
			"FEISHU_BOT_SECRETS":    "",
			"TELEGRAM_BOT_TOKEN":    "",
			"TELEGRAM_CHAT_ID":      "",
			"TELEGRAM_CHAT_IDS":     "",
			"TELEGRAM_API_URL":      "",
			"WECOM_BOT_WEBHOOK":     "",
			"WECOM_BOT_WEBHOOKS":    "",
		}),
		laraveltest.RefreshDatabase,
		// Uploads, exports and imports go to a temporary directory per test,
		// never into the project's storage/.
		laraveltest.FakeDisk("local", "public"),
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
