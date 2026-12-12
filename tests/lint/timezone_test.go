package lint_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"app/internal/clocktz"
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
