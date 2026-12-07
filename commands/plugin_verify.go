package commands

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// A plugin may ship plugins/<name>/PLUGIN.toml and/or plugins/<name>/SIGNATURE
// (docs/plugins.md, "Signing and review"):
//
//	checksum  = "sha256:<hex>"   # over the package's go.mod and non-test .go files
//	signed_by = "<ed25519 public key hex, or a publisher label>"
//	signature = "<hex>"          # or the SIGNATURE file: ed25519 over the checksum string
//
// plugin:install checks them before it changes anything. PLUGIN_TRUSTED_KEYS
// lists the public keys (hex, comma separated) whose signatures are accepted,
// and PLUGIN_REQUIRE_SIGNATURE=true turns every finding below into a refusal.

type pluginManifest struct {
	SignedBy  string
	Checksum  string
	Signature string
}

// readManifest reads PLUGIN.toml and the signature file in a package
// directory, and reports whether either exists. It reads the flat
// key = "value" lines this scaffolding needs, not all of TOML.
func readManifest(dir string) (m pluginManifest, found bool, err error) {
	if data, err := os.ReadFile(filepath.Join(dir, "PLUGIN.toml")); err == nil {
		found = true
		for key, value := range parseFlatTOML(string(data)) {
			switch key {
			case "signed_by":
				m.SignedBy = value
			case "checksum":
				m.Checksum = value
			case "signature":
				m.Signature = value
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return m, false, err
	}

	for _, name := range []string{"SIGNATURE", "PLUGIN.sig"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return m, false, err
		}
		found = true
		m.Signature = strings.TrimSpace(string(data))
		break
	}

	return m, found, nil
}

func parseFlatTOML(src string) map[string]string {
	values := map[string]string{}
	for line := range strings.Lines(src) {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, `"`) {
			if end := strings.Index(value[1:], `"`); end >= 0 {
				value = value[1 : end+1]
			}
		} else if i := strings.Index(value, "#"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		values[strings.TrimSpace(key)] = value
	}

	return values
}

// pluginChecksum hashes a package's go.mod and non-test .go files: each file's
// slash path and content (line endings normalised, so a Windows checkout
// matches), in path order.
func pluginChecksum(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != dir && (strings.HasPrefix(name, ".") || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if name == "go.mod" || (strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")) {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if !slices.Contains(files, "go.mod") {
		return "", errors.New("no go.mod: not a plugin package")
	}
	slices.Sort(files)

	outer := sha256.New()
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		inner := sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
		fmt.Fprintf(outer, "%s\x00%x\n", rel, inner)
	}

	return "sha256:" + hex.EncodeToString(outer.Sum(nil)), nil
}

// trustedKeys parses PLUGIN_TRUSTED_KEYS: ed25519 public keys in hex.
func trustedKeys(list string) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for _, field := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		key, err := hex.DecodeString(field)
		if err != nil || len(key) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("PLUGIN_TRUSTED_KEYS holds %q: use ed25519 public keys as 64 hex characters, comma separated", field)
		}
		keys = append(keys, key)
	}

	return keys, nil
}

// verifyPlugin checks what plugins/<name> ships against its manifest and
// PLUGIN_TRUSTED_KEYS, and returns what it found. With
// PLUGIN_REQUIRE_SIGNATURE=true it fails unless the package carries an
// ed25519 signature, over its current checksum, from a trusted key; without
// it, an unsigned plugin passes and a bad one only draws a warning.
func verifyPlugin(root, name string, getenv func(string) string) (notes []string, err error) {
	if !pluginName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a plugin name: use lowercase letters and digits, such as dingtalk", name)
	}
	require, _ := strconv.ParseBool(strings.TrimSpace(getenv("PLUGIN_REQUIRE_SIGNATURE")))
	finding := func(format string, args ...any) ([]string, error) {
		message := fmt.Sprintf(format, args...)
		if require {
			return notes, fmt.Errorf("plugin %s refused (PLUGIN_REQUIRE_SIGNATURE=true): %s", name, message)
		}

		return append(notes, "warning: "+message), nil
	}

	pkg := filepath.Join(root, "plugins", name)
	if !fileExists(filepath.Join(pkg, "go.mod")) {
		return finding("plugins/%s has no package to verify; a published package is covered by go.sum only", name)
	}
	manifest, found, err := readManifest(pkg)
	if err != nil {
		return notes, err
	}
	if !found {
		return finding("plugins/%s ships no PLUGIN.toml or SIGNATURE: it is unsigned", name)
	}
	sum, err := pluginChecksum(pkg)
	if err != nil {
		return notes, err
	}

	if manifest.Checksum != "" {
		if !strings.EqualFold(manifest.Checksum, sum) {
			return finding("checksum mismatch: PLUGIN.toml says %s but plugins/%s hashes to %s", manifest.Checksum, name, sum)
		}
		notes = append(notes, "Checksum matches PLUGIN.toml: "+sum)
	}
	if manifest.Signature == "" {
		if manifest.Checksum == "" {
			return finding("PLUGIN.toml has no checksum or signature")
		}
		if require {
			return finding("the package has a checksum but no signature")
		}

		return append(notes, "plugins/"+name+" is not signed: the checksum shows integrity only"), nil
	}

	keys, err := trustedKeys(getenv("PLUGIN_TRUSTED_KEYS"))
	if err != nil {
		return notes, err
	}
	if len(keys) == 0 {
		return finding("plugins/%s is signed but PLUGIN_TRUSTED_KEYS names no key to check it with", name)
	}
	signature, err := hex.DecodeString(manifest.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return finding("the signature is not %d bytes of hex", ed25519.SignatureSize)
	}
	if hint, err := hex.DecodeString(manifest.SignedBy); err == nil && len(hint) == ed25519.PublicKeySize {
		keys = slices.DeleteFunc(keys, func(key ed25519.PublicKey) bool { return !bytes.Equal(key, hint) })
		if len(keys) == 0 {
			return finding("signed_by %s is not in PLUGIN_TRUSTED_KEYS", manifest.SignedBy)
		}
	}
	if !slices.ContainsFunc(keys, func(key ed25519.PublicKey) bool { return ed25519.Verify(key, []byte(sum), signature) }) {
		return finding("the signature does not verify against a trusted key for %s", sum)
	}

	signer := cmp.Or(manifest.SignedBy, "a trusted key")

	return append(notes, "Signature verified, signed by "+signer), nil
}

// signPlugin signs plugins/<name> with an ed25519 key (a 32-byte seed or a
// 64-byte private key, in hex): it writes SIGNATURE and sets checksum and
// signed_by in PLUGIN.toml, leaving its other lines alone.
func signPlugin(root, name, keyHex string) (notes []string, err error) {
	if !pluginName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a plugin name: use lowercase letters and digits, such as dingtalk", name)
	}
	raw, err := hex.DecodeString(strings.TrimSpace(keyHex))
	var key ed25519.PrivateKey
	switch {
	case err != nil:
		return nil, errors.New("-key is not hex: give a 32-byte seed or a 64-byte ed25519 private key")
	case len(raw) == ed25519.SeedSize:
		key = ed25519.NewKeyFromSeed(raw)
	case len(raw) == ed25519.PrivateKeySize:
		key = ed25519.PrivateKey(raw)
	default:
		return nil, errors.New("-key is not hex: give a 32-byte seed or a 64-byte ed25519 private key")
	}

	pkg := filepath.Join(root, "plugins", name)
	sum, err := pluginChecksum(pkg)
	if err != nil {
		return nil, fmt.Errorf("plugins/%s: %w", name, err)
	}
	public := hex.EncodeToString(key.Public().(ed25519.PublicKey))

	manifestPath := filepath.Join(pkg, "PLUGIN.toml")
	existing, err := os.ReadFile(manifestPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	signedBy := public
	if label := parseFlatTOML(string(existing))["signed_by"]; label != "" {
		if decoded, err := hex.DecodeString(label); err != nil || len(decoded) != ed25519.PublicKeySize {
			signedBy = label
		}
	}
	updated := setFlatTOML(string(existing), map[string]string{"checksum": sum, "signed_by": signedBy}, "signature")
	if err := os.WriteFile(manifestPath, []byte(updated), 0o644); err != nil {
		return nil, err
	}
	signature := hex.EncodeToString(ed25519.Sign(key, []byte(sum)))
	if err := os.WriteFile(filepath.Join(pkg, "SIGNATURE"), []byte(signature+"\n"), 0o644); err != nil {
		return nil, err
	}

	return []string{"plugins/" + name + "/PLUGIN.toml: checksum " + sum, "plugins/" + name + "/SIGNATURE written; trust it with PLUGIN_TRUSTED_KEYS=" + public}, nil
}

// setFlatTOML sets key = "value" lines (replacing a key's first line,
// appending the rest) and drops the lines of the keys in drop.
func setFlatTOML(src string, set map[string]string, drop ...string) string {
	var out []string
	done := map[string]bool{}
	for line := range strings.Lines(src) {
		line = strings.TrimRight(line, "\r\n")
		key, _, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		switch {
		case !ok || strings.HasPrefix(strings.TrimSpace(line), "#"):
			out = append(out, line)
		case slices.Contains(drop, key):
		case set[key] != "" && !done[key]:
			out = append(out, key+` = "`+set[key]+`"`)
			done[key] = true
		case set[key] != "":
		default:
			out = append(out, line)
		}
	}
	for _, key := range []string{"signed_by", "checksum"} {
		if value, ok := set[key]; ok && !done[key] {
			out = append(out, key+` = "`+value+`"`)
		}
	}

	return strings.Join(out, "\n") + "\n"
}

// pluginEnv reads a setting from the process environment, then from the
// project's .env, since these commands run before the application boots.
func pluginEnv(root string) func(string) string {
	dotenv := map[string]string{}
	if file, err := os.Open(filepath.Join(root, ".env")); err == nil {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			key, value, ok := strings.Cut(line, "=")
			if !ok || strings.HasPrefix(line, "#") {
				continue
			}
			dotenv[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}

	return func(key string) string {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}

		return dotenv[key]
	}
}

// PluginVerify checks a plugin's checksum and signature without installing it.
type PluginVerify struct{}

func (*PluginVerify) Name() string { return "plugin:verify" }
func (*PluginVerify) Description() string {
	return "Check plugins/<name> against its PLUGIN.toml / SIGNATURE and PLUGIN_TRUSTED_KEYS"
}

func (*PluginVerify) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The plugin's name, such as dingtalk", Required: true}}
}

func (*PluginVerify) Run(_ context.Context, term *console.Console) error {
	notes, err := verifyPlugin(".", term.Args[0], pluginEnv("."))
	for _, note := range notes {
		term.Info(note)
	}
	if err != nil {
		return err
	}
	if sum, err := pluginChecksum(filepath.Join("plugins", term.Args[0])); err == nil {
		term.Line("Checksum: " + sum)
	}

	return nil
}

// PluginSign signs a plugin you wrote, for the installs that require it.
type PluginSign struct {
	key string
}

func (*PluginSign) Name() string { return "plugin:sign" }
func (*PluginSign) Description() string {
	return "Write plugins/<name>/SIGNATURE and the checksum in PLUGIN.toml with an ed25519 key"
}

func (c *PluginSign) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.key, "key", "", "ed25519 private key `hex` (a 32-byte seed or a 64-byte key); PLUGIN_SIGNING_KEY if empty")
}

func (*PluginSign) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The plugin's name, such as dingtalk", Required: true}}
}

func (c *PluginSign) Run(_ context.Context, term *console.Console) error {
	key := cmp.Or(c.key, pluginEnv(".")("PLUGIN_SIGNING_KEY"))
	notes, err := signPlugin(".", term.Args[0], key)
	for _, note := range notes {
		term.Info(note)
	}
	if err != nil {
		return err
	}
	term.Success("Signed " + term.Args[0] + ".")

	return nil
}
