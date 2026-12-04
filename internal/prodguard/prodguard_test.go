package prodguard_test

import (
	"testing"

	"go.laravel.com/config"

	"app/internal/prodguard"
)

func TestCheckAllowsLocalDefaults(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"APP_ENV": "local", "APP_DEBUG": "true", "CACHE_STORE": "file",
	})
	if err := prodguard.Check(env); err != nil {
		t.Fatal(err)
	}
}

func TestCheckRejectsDebugInProduction(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "true", "APP_KEY": "base64:test",
		"CACHE_STORE": "database", "SESSION_DRIVER": "database",
	})
	if err := prodguard.Check(env); err == nil {
		t.Fatal("expected APP_DEBUG error")
	}
}

func TestCheckRejectsFileCacheInProduction(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "APP_KEY": "base64:test",
		"CACHE_STORE": "file", "SESSION_DRIVER": "database",
	})
	if err := prodguard.Check(env); err == nil {
		t.Fatal("expected CACHE_STORE error")
	}
}

func TestCheckRejectsIncompleteTenancyHosts(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "APP_KEY": "base64:test",
		"CACHE_STORE": "redis", "SESSION_DRIVER": "database",
		"TENANCY_ENABLED": "true",
	})
	if err := prodguard.Check(env); err == nil {
		t.Fatal("expected TENANCY host error")
	}
}
