package lint_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"app/internal/clocktz"
	"app/models"
	"app/modules/media"
	"app/modules/settings"
)

var catalogEntry = regexp.MustCompile(`(?m)^\s+'?([A-Za-z_+-]+(?:/[A-Za-z_+-]+)*)'?: \{ label:`)

// A zone the UI offers but the server doesn't know would silently filter in
// UTC, so both lists must name the same zones.
func TestTimezoneCatalogMatchesServer(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(moduleRoot(t), "resources", "js", "lib", "timezone.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var ui []string
	for _, m := range catalogEntry.FindAllStringSubmatch(string(src), -1) {
		ui = append(ui, m[1])
	}
	server := clocktz.Names()
	slices.Sort(ui)
	slices.Sort(server)
	if !slices.Equal(ui, server) {
		t.Fatalf("timezoneCatalog in resources/js/lib/timezone.ts lists %v; clocktz.Supported lists %v", ui, server)
	}
}

var (
	menuIcon    = regexp.MustCompile(`Icon:\s*"([A-Za-z0-9]+)"`)
	iconMap     = regexp.MustCompile(`(?s)const icons: Record<string, LucideIcon> = \{(.*?)\};`)
	iconMapItem = regexp.MustCompile(`(?m)^\s+([A-Za-z0-9]+)\s*[,:]`)
	secConst    = regexp.MustCompile(`(?m)^\s+Sec[A-Za-z]+\s*=\s*"([^"]+)"`)
)

// A menu icon the sidebar doesn't import renders as nothing, without an error.
func TestMenuIconsAreInTheSidebarMap(t *testing.T) {
	root := moduleRoot(t)
	src, err := os.ReadFile(filepath.Join(root, "resources", "js", "components", "admin-shell", "nav.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	block := iconMap.FindSubmatch(src)
	if block == nil {
		t.Fatal("nav.tsx: icons map not found")
	}
	known := map[string]bool{}
	for _, m := range iconMapItem.FindAllSubmatch(block[1], -1) {
		known[string(m[1])] = true
	}
	walkGo(t, root, false, func(rel string, src []byte) error {
		for _, m := range menuIcon.FindAllSubmatch(src, -1) {
			if !known[string(m[1])] {
				t.Errorf("%s: menu icon %q is missing from the icons map in resources/js/components/admin-shell/nav.tsx", rel, m[1])
			}
		}
		return nil
	})
}

// The security log filter offers models.SecEvents, so a new Sec* event must
// join that list or nobody can filter by it.
func TestSecurityEventsAreAllListed(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(moduleRoot(t), "models", "security_log.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range secConst.FindAllSubmatch(src, -1) {
		if !slices.Contains(models.SecEvents, string(m[1])) {
			t.Errorf("security event %q is missing from models.SecEvents", m[1])
		}
	}
}

var clientChunk = regexp.MustCompile(`const CHUNK_BYTES = (\d+) \* 1024;`)

// The server sizes its part-count limit on the browser's part size, so a
// smaller client part would refuse large files without any test noticing.
func TestMediaChunkSizeMatchesClient(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(moduleRoot(t), "resources", "js", "lib", "media-upload.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := clientChunk.FindSubmatch(src)
	if m == nil {
		t.Fatal("media-upload.ts: CHUNK_BYTES = <n> * 1024 not found")
	}
	kb, _ := strconv.Atoi(string(m[1]))
	if kb*1024 != media.ClientChunkBytes {
		t.Fatalf("media-upload.ts sends %d KB parts; media.ClientChunkBytes is %d KB", kb, media.ClientChunkBytes/1024)
	}
}

var (
	brandColorItem  = regexp.MustCompile(`\{ id: '([a-z]+)', label:`)
	accentLightRule = regexp.MustCompile(`:root\[data-accent='([a-z]+)'\]`)
	accentDarkRule  = regexp.MustCompile(`:root\.dark\[data-accent='([a-z]+)'\]`)
)

// A brand colour the server accepts but the UI doesn't offer, or that
// app.css gives no shades, saves fine and then leaves the console neutral.
func TestBrandColorsMatchTheUIAndStylesheet(t *testing.T) {
	root := moduleRoot(t)
	want := slices.Sorted(slices.Values(settings.BrandColors))
	for _, source := range []struct {
		file    string
		pattern *regexp.Regexp
	}{
		{filepath.Join("resources", "js", "lib", "brand.ts"), brandColorItem},
		{filepath.Join("resources", "css", "app.css"), accentLightRule},
		{filepath.Join("resources", "css", "app.css"), accentDarkRule},
	} {
		src, err := os.ReadFile(filepath.Join(root, source.file))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range source.pattern.FindAllStringSubmatch(string(src), -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s (%s) lists %v; settings.BrandColors lists %v", source.file, source.pattern, got, want)
		}
	}
}
