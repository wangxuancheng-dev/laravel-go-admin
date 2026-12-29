package feature_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/laraveltest"
)

func TestOnlyBuiltAssetsAreCachedByACDN(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	assets := filepath.Join(dir, "public", "build", "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{filepath.Join(assets, "app-4f2a.js"), filepath.Join(dir, "public", "theme.js")} {
		if err := os.WriteFile(name, []byte("1"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"APP_BASE_PATH": dir}))

	const private = "private, no-cache"
	client.Get("/build/assets/app-4f2a.js").AssertOK().AssertHeader("Cache-Control", "public, max-age=31536000, immutable")
	client.Get("/build/assets/gone-1b3c.js").AssertNotFound().AssertHeader("Cache-Control", private)
	client.Get("/theme.js").AssertOK().AssertHeader("Cache-Control", private)
	client.Get("/login").AssertOK().AssertHeader("Cache-Control", private)
	client.Get("/api/v1/openapi.json").AssertHeader("Cache-Control", private)

	as := client.ActingAs(&admin)
	as.Get("/admin/users").AssertOK().AssertHeader("Cache-Control", private)
	as.Get("/build/assets/app-4f2a.js").AssertOK().AssertHeaderMissing("Set-Cookie")
}
