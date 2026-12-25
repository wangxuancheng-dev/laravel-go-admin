package commands

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"go.laravel.com/console"
)

// UpgradeCheck prints release version and common post-upgrade steps.
type UpgradeCheck struct{}

func (*UpgradeCheck) Name() string        { return "upgrade:check" }
func (*UpgradeCheck) Description() string { return "Print version and post-upgrade checklist" }
func (*UpgradeCheck) Flags(*flag.FlagSet) {}

func (*UpgradeCheck) Run(ctx context.Context, c *console.Console) error {
	version := strings.TrimSpace(readFile("VERSION"))
	if version == "" {
		version = "unknown"
	}
	c.Info(fmt.Sprintf("Laravel Go Admin %s", version))
	c.Line("")
	c.Info("Upgrade checklist")
	c.Line("  1. laravel migrate")
	c.Line("  2. laravel db:seed          # syncs new permissions; never resets passwords")
	c.Line("  3. laravel tenants:migrate  # when tenancy is on")
	c.Line("  4. Compare .env with .env.example for new keys")
	c.Line("  5. Queue workers: --queue=fast,tenant,slow,default")
	c.Line("  6. Read UPGRADING.md for this release")
	c.Line("")

	missing := missingEnvKeys(".env.example", ".env")
	if len(missing) == 0 {
		c.Info("No missing keys vs .env.example (or .env is absent).")
		return nil
	}
	c.Warn(fmt.Sprintf("%d .env.example keys are unset in .env:", len(missing)))
	for _, key := range missing {
		c.Line("  - " + key)
	}
	return nil
}

func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func missingEnvKeys(examplePath, envPath string) []string {
	example, err := parseEnvKeys(examplePath)
	if err != nil {
		return nil
	}
	env, err := parseEnvKeys(envPath)
	if err != nil {
		keys := make([]string, 0, len(example))
		for key := range example {
			keys = append(keys, key)
		}
		return keys
	}
	var missing []string
	for key := range example {
		if _, ok := env[key]; !ok {
			missing = append(missing, key)
		}
	}
	return missing
}

func parseEnvKeys(path string) (map[string]struct{}, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]struct{}{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key != "" {
			out[key] = struct{}{}
		}
	}
	return out, sc.Err()
}
