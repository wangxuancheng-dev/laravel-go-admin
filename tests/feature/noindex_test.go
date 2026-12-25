package feature_test

import (
	"net/url"
	"testing"
)

func TestSearchEnginesAreKeptOutOfPrivatePages(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	guest := client.NewBrowser()
	for _, page := range []string{acmeURL + "/login", acmeURL + "/admin", acmeURL + "/admin/users", platformURL + "/login", platformURL + "/platform",
		acmeURL + "/", acmeURL + "/articles", acmeURL + "/support", platformURL + "/support",
		acmeURL + "/pay", acmeURL + "/members/login", acmeURL + "/members/account",
	} {
		if got := guest.Get(page).Header.Get("X-Robots-Tag"); got != "noindex, nofollow" {
			t.Errorf("%s: X-Robots-Tag = %q", page, got)
		}
	}

	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}})
	owner.Put(acmeURL+"/admin/settings", url.Values{
		"site_name": {"Acme"}, "default_timezone": {"UTC"}, "default_locale": {"en"}, "search_indexing": {"1"},
	}).AssertRedirect(acmeURL + "/admin/settings")
	for path, want := range map[string]string{
		"/": "", "/articles": "", "/support": "",
		"/pay": "noindex, nofollow", "/members/login": "noindex, nofollow", "/login": "noindex, nofollow",
	} {
		if got := guest.Get(acmeURL + path).Header.Get("X-Robots-Tag"); got != want {
			t.Errorf("listed %s: X-Robots-Tag = %q, want %q", path, got, want)
		}
	}
}
