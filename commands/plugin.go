package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// The commands below do the steps in docs/plugins.md for a plugin whose app
// module is already in modules/<name>: the go.mod entries and the lines in
// bootstrap/app.go. A plugin's package is its own Go module, so installing
// from another repository means copying its modules/<name> directory in (and
// giving -require for the package), then running this.

var pluginName = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

// PluginInstall registers a plugin: its go.mod entries and its bootstrap lines.
type PluginInstall struct {
	require string
}

func (*PluginInstall) Name() string { return "plugin:install" }
func (*PluginInstall) Description() string {
	return "Register a plugin from modules/<name> in go.mod and bootstrap/app.go"
}

func (c *PluginInstall) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.require, "require", "", "Require this published package `module@version` instead of plugins/<name>")
}

func (*PluginInstall) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The plugin's name, such as dingtalk", Required: true}}
}

func (c *PluginInstall) Run(ctx context.Context, term *console.Console) error {
	notes, err := installPlugin(ctx, ".", term.Args[0], c.require)
	for _, note := range notes {
		term.Info(note)
	}
	if err != nil {
		return err
	}
	term.Success("Registered " + term.Args[0] + ".")
	term.Line("Next: add its variables to .env.example and .env, run go mod tidy, then go build ./... && npm run build")

	return nil
}

// PluginRemove unregisters a plugin, and with -purge deletes its directories.
type PluginRemove struct {
	purge bool
}

func (*PluginRemove) Name() string { return "plugin:remove" }
func (*PluginRemove) Description() string {
	return "Unregister a plugin from go.mod and bootstrap/app.go (-purge also deletes its directories)"
}

func (c *PluginRemove) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.purge, "purge", false, "Also delete modules/<name> and plugins/<name>")
}

func (*PluginRemove) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The plugin's name, such as dingtalk", Required: true}}
}

func (c *PluginRemove) Run(ctx context.Context, term *console.Console) error {
	notes, err := removePlugin(ctx, ".", term.Args[0], c.purge)
	for _, note := range notes {
		term.Info(note)
	}
	if err != nil {
		return err
	}
	term.Success("Removed " + term.Args[0] + ".")
	term.Line("Next: delete its variables from .env.example and .env, run go mod tidy, then go build ./... && npm run types:check && npm run build")
	term.Line("What it stored stays in each database; migrations are forward-only.")

	return nil
}

// installPlugin returns what it did, even when it fails part way.
func installPlugin(ctx context.Context, root, name, require string) (notes []string, err error) {
	if !pluginName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a plugin name: use lowercase letters and digits, such as dingtalk", name)
	}
	if _, err := os.Stat(filepath.Join(root, "modules", name, "module.go")); err != nil {
		return nil, fmt.Errorf("modules/%s/module.go not found: copy the plugin's app module there first", name)
	}

	verified, err := verifyPlugin(root, name, pluginEnv(root))
	notes = append(notes, verified...)
	if err != nil {
		return notes, err
	}

	switch {
	case require != "":
		if err := goModEdit(ctx, root, "-require="+require); err != nil {
			return notes, err
		}
		notes = append(notes, "go.mod: require "+require)
	case fileExists(filepath.Join(root, "plugins", name, "go.mod")):
		path := "plugins/" + name
		if err := goModEdit(ctx, root, "-require="+path+"@v0.0.0", "-replace="+path+"=./"+path); err != nil {
			return notes, err
		}
		notes = append(notes, "go.mod: require and replace "+path)
	default:
		notes = append(notes, "No plugins/"+name+" package found: go.mod left alone")
	}

	changed, err := editBootstrap(root, func(src string) (string, error) { return addModule(src, name) })
	if err != nil {
		return notes, err
	}
	if changed {
		notes = append(notes, "bootstrap/app.go: imported app/modules/"+name+" and listed "+name+".Module")
	} else {
		notes = append(notes, "bootstrap/app.go already lists "+name+".Module")
	}

	return notes, nil
}

func removePlugin(ctx context.Context, root, name string, purge bool) (notes []string, err error) {
	if !pluginName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a plugin name: use lowercase letters and digits, such as dingtalk", name)
	}

	changed, err := editBootstrap(root, func(src string) (string, error) { return dropModule(src, name) })
	if err != nil {
		return notes, err
	}
	if changed {
		notes = append(notes, "bootstrap/app.go: removed "+name+".Module and its import")
	} else {
		notes = append(notes, "bootstrap/app.go didn't list "+name+".Module")
	}

	path := "plugins/" + name
	if err := goModEdit(ctx, root, "-droprequire="+path, "-dropreplace="+path); err != nil {
		return notes, err
	}
	notes = append(notes, "go.mod: dropped "+path)

	if purge {
		for _, dir := range []string{filepath.Join("modules", name), filepath.Join("plugins", name)} {
			if !fileExists(filepath.Join(root, dir)) {
				continue
			}
			if err := os.RemoveAll(filepath.Join(root, dir)); err != nil {
				return notes, err
			}
			notes = append(notes, "Deleted "+filepath.ToSlash(dir))
		}
	}

	return notes, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func goModEdit(ctx context.Context, root string, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", append([]string{"mod", "edit"}, args...)...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go mod edit: %w: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}

// editBootstrap rewrites bootstrap/app.go with change, and reports whether
// that changed it.
func editBootstrap(root string, change func(src string) (string, error)) (bool, error) {
	file := filepath.Join(root, "bootstrap", "app.go")
	src, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	updated, err := change(string(src))
	if err != nil || updated == string(src) {
		return false, err
	}
	formatted, err := format.Source([]byte(updated))
	if err != nil {
		return false, fmt.Errorf("bootstrap/app.go no longer parses after the edit: %w", err)
	}

	return true, os.WriteFile(file, formatted, 0o644)
}

// addModule imports app/modules/<name> and adds <name>.Module as the last
// argument of module.Register.
func addModule(src, name string) (string, error) {
	importLine := "\t\"app/modules/" + name + "\""
	listLine := "\t\t" + name + ".Module,"
	lines := strings.Split(src, "\n")
	if slices.Contains(lines, importLine) && slices.Contains(lines, listLine) {
		return src, nil
	}

	last := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "\t\"app/modules/") {
			last = i
		}
	}
	register := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "\tmodule.Register(") })
	if last < 0 || register < 0 {
		return "", errors.New("bootstrap/app.go has no app/modules imports or module.Register( call to extend")
	}
	closing := -1
	for i := register + 1; i < len(lines); i++ {
		if lines[i] == "\t)" {
			closing = i
			break
		}
	}
	if closing < 0 {
		return "", errors.New("couldn't find the end of module.Register( in bootstrap/app.go")
	}

	if !slices.Contains(lines, listLine) {
		lines = append(lines[:closing], append([]string{listLine}, lines[closing:]...)...)
	}
	if !slices.Contains(lines, importLine) {
		lines = append(lines[:last+1], append([]string{importLine}, lines[last+1:]...)...)
	}

	return strings.Join(lines, "\n"), nil
}

// dropModule removes what addModule adds.
func dropModule(src, name string) (string, error) {
	drop := map[string]bool{"\t\"app/modules/" + name + "\"": true, "\t\t" + name + ".Module,": true}
	var kept []string
	for _, line := range strings.Split(src, "\n") {
		if !drop[line] {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, "\n"), nil
}
