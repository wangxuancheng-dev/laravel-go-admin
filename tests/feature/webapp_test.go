package feature_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/media"
	"app/modules/settings"
)

func TestVisitorsCanInstallAWorkspacesSite(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	const link = `<link rel="manifest" href="/manifest.webmanifest">`
	client.Get("/").AssertOK().AssertSee(link)
	client.Get("/login").AssertOK().AssertDontSee(link)
	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().AssertDontSee(link)

	if err := settings.Put(client.Context(), settings.KeySiteName, "Acme Shop"); err != nil {
		t.Fatal(err)
	}
	client.Get("/manifest.webmanifest").AssertOK().
		AssertHeader("Content-Type", "application/manifest+json").
		AssertSee(`"name":"Acme Shop"`).AssertSee(`/app-icon/512.png?v=0`)
	client.Get("/app-icon/192.png").AssertRedirect("/app-icon-192.png")
	client.Get("/app-icon/9999.png").AssertNotFound()

	var logo bytes.Buffer
	if err := png.Encode(&logo, image.NewRGBA(image.Rect(0, 0, 60, 20))); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Upload("/admin/media", nil, webtest.File{Field: "file", Name: "brand.png", Content: logo.Bytes()})
	file, err := model.Query[media.MediaFile]().Where("name", "=", "brand.png").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(file.ID, 10)
	if err := settings.Put(client.Context(), settings.KeyLogoMediaID, id); err != nil {
		t.Fatal(err)
	}
	client.Get("/manifest.webmanifest").AssertSee(`/app-icon/512.png?v=` + id)
	for range 2 { // drawn, then from the cache
		res := client.Get("/app-icon/192.png").AssertOK().AssertHeader("Content-Type", "image/png")
		icon, err := png.DecodeConfig(strings.NewReader(res.Body))
		if err != nil || icon.Width != 192 || icon.Height != 192 {
			t.Fatalf("icon = %+v, %v", icon, err)
		}
	}
}

func TestEveryPageIsTitledWithTheWorkspacesName(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	if err := settings.Put(client.Context(), settings.KeySiteName, "100%s Acme"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/login", "/members/login"} {
		client.Get(path).AssertOK().AssertTitle("100%s Acme")
	}
	client.Get("/articles").AssertTitle("Articles · 100%s Acme")
	client.Get("/nowhere").AssertNotFound().AssertTitle("Not Found")
}

func TestOnlyAWorkspacesVisitorHostsAreInstallable(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	acmeDomain(t, client, tenant, "admin.acme.example", models.DomainConsole)
	guest := client.NewBrowser()
	guest.Get(acmeURL + "/manifest.webmanifest").AssertStatus(http.StatusOK)
	guest.Get("http://admin.acme.example/manifest.webmanifest").AssertNotFound()
	guest.Get(platformURL + "/manifest.webmanifest").AssertNotFound()
}
