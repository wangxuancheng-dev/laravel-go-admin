package commands

import (
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"
)

func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// signedPlugin is pluginApp with plugins/wecom signed by a fresh key, whose
// public key it returns.
func signedPlugin(t *testing.T) string {
	t.Helper()
	pluginApp(t)
	writeFile(t, "plugins/wecom/wecom.go", "package wecom\n")

	seed := make([]byte, ed25519.SeedSize)
	seed[0] = 7
	key := ed25519.NewKeyFromSeed(seed)
	if _, err := signPlugin(".", "wecom", hex.EncodeToString(seed)); err != nil {
		t.Fatal(err)
	}

	return hex.EncodeToString(key.Public().(ed25519.PublicKey))
}

func TestVerifyPassesASignedPluginFromATrustedKey(t *testing.T) {
	public := signedPlugin(t)

	notes, err := verifyPlugin(".", "wecom", envOf(map[string]string{"PLUGIN_TRUSTED_KEYS": "ab" + strings.Repeat("00", 31) + "," + public, "PLUGIN_REQUIRE_SIGNATURE": "true"}))
	if err != nil {
		t.Fatalf("%v (%v)", err, notes)
	}
	if got := strings.Join(notes, "\n"); !strings.Contains(got, "Signature verified") || !strings.Contains(got, "Checksum matches") {
		t.Errorf("notes = %v", notes)
	}
}

func TestVerifyFailsWhenTheFilesChangeAfterSigning(t *testing.T) {
	public := signedPlugin(t)
	writeFile(t, "plugins/wecom/wecom.go", "package wecom\n\nfunc Backdoor() {}\n")
	env := map[string]string{"PLUGIN_TRUSTED_KEYS": public}

	if _, err := verifyPlugin(".", "wecom", envOf(env)); err != nil {
		t.Fatalf("a mismatch only warns while a signature isn't required: %v", err)
	}
	notes, _ := verifyPlugin(".", "wecom", envOf(env))
	if !strings.Contains(strings.Join(notes, "\n"), "checksum mismatch") {
		t.Errorf("notes = %v", notes)
	}

	env["PLUGIN_REQUIRE_SIGNATURE"] = "true"
	if _, err := verifyPlugin(".", "wecom", envOf(env)); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v", err)
	}
}

func TestVerifyFailsOnASignatureFromAnUntrustedKey(t *testing.T) {
	signedPlugin(t)
	other := strings.Repeat("11", ed25519.PublicKeySize)

	_, err := verifyPlugin(".", "wecom", envOf(map[string]string{"PLUGIN_TRUSTED_KEYS": other, "PLUGIN_REQUIRE_SIGNATURE": "true"}))
	if err == nil {
		t.Fatal("an untrusted signer was accepted")
	}

	if _, err := verifyPlugin(".", "wecom", envOf(map[string]string{"PLUGIN_REQUIRE_SIGNATURE": "true"})); err == nil {
		t.Fatal("a signature was accepted with no trusted keys")
	}
	if _, err := verifyPlugin(".", "wecom", envOf(map[string]string{"PLUGIN_TRUSTED_KEYS": "not-hex"})); err == nil {
		t.Fatal("a malformed trusted key was accepted")
	}
}

func TestVerifyRequiringASignatureRefusesUnsignedAndChecksumOnlyPlugins(t *testing.T) {
	pluginApp(t)
	require := envOf(map[string]string{"PLUGIN_REQUIRE_SIGNATURE": "true"})

	if _, err := verifyPlugin(".", "wecom", require); err == nil {
		t.Fatal("an unsigned plugin passed")
	}
	if notes, err := verifyPlugin(".", "wecom", envOf(nil)); err != nil || len(notes) != 1 || !strings.Contains(notes[0], "unsigned") {
		t.Fatalf("notes = %v, err = %v", notes, err)
	}

	sum, err := pluginChecksum("plugins/wecom")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, "plugins/wecom/PLUGIN.toml", "checksum = \""+sum+"\"\n")
	if _, err := verifyPlugin(".", "wecom", envOf(nil)); err != nil {
		t.Fatalf("a matching checksum should pass: %v", err)
	}
	if _, err := verifyPlugin(".", "wecom", require); err == nil || !strings.Contains(err.Error(), "no signature") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallRefusesAPluginThatFailsVerificationBeforeChangingAnything(t *testing.T) {
	public := signedPlugin(t)
	writeFile(t, ".env", "PLUGIN_REQUIRE_SIGNATURE=true\nPLUGIN_TRUSTED_KEYS="+public+"\n")
	writeFile(t, "plugins/wecom/wecom.go", "package wecom\n\n// tampered\n")

	if _, err := installPlugin(t.Context(), ".", "wecom", ""); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("err = %v", err)
	}
	if read(t, "bootstrap/app.go") != bootstrapSource || strings.Contains(read(t, "go.mod"), "plugins/wecom") {
		t.Error("a refused install changed the project")
	}

	signPluginAgain(t)
	if _, err := installPlugin(t.Context(), ".", "wecom", ""); err != nil {
		t.Fatalf("a re-signed plugin should install: %v", err)
	}
}

func signPluginAgain(t *testing.T) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = 7
	if _, err := signPlugin(".", "wecom", hex.EncodeToString(seed)); err != nil {
		t.Fatal(err)
	}
}

func TestSigningKeepsOtherManifestLines(t *testing.T) {
	pluginApp(t)
	writeFile(t, "plugins/wecom/PLUGIN.toml", "# acme\nname = \"wecom\"\nsigned_by = \"Acme Ltd\"\nchecksum = \"sha256:old\"\nsignature = \"00\"\n")

	if _, err := signPlugin(".", "wecom", strings.Repeat("01", ed25519.SeedSize)); err != nil {
		t.Fatal(err)
	}

	manifest := read(t, "plugins/wecom/PLUGIN.toml")
	for _, want := range []string{"# acme\n", "name = \"wecom\"\n", "signed_by = \"Acme Ltd\"\n"} {
		if !strings.Contains(manifest, want) {
			t.Errorf("manifest lost %q:\n%s", want, manifest)
		}
	}
	if strings.Contains(manifest, "sha256:old") || strings.Contains(manifest, "signature") {
		t.Errorf("manifest = %s", manifest)
	}
	if _, err := signPlugin(".", "wecom", "xyz"); err == nil {
		t.Error("a malformed key was accepted")
	}
}
