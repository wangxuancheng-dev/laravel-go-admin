package feature_test

import "testing"

func TestSearchEnginesAreKeptOutOfPrivatePages(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	guest := client.NewBrowser()
	for _, url := range []string{acmeURL + "/login", acmeURL + "/admin", acmeURL + "/admin/users", platformURL + "/login", platformURL + "/platform",
		acmeURL + "/pay", acmeURL + "/members/login", acmeURL + "/members/account",
	} {
		if got := guest.Get(url).Header.Get("X-Robots-Tag"); got != "noindex, nofollow" {
			t.Errorf("%s: X-Robots-Tag = %q", url, got)
		}
	}
	if got := guest.Get(acmeURL + "/support").Header.Get("X-Robots-Tag"); got != "" {
		t.Errorf("visitors' page: X-Robots-Tag = %q", got)
	}
}
