package attest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func needCosign(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("cosign"); err != nil {
		t.Skip("cosign not installed")
	}
}

// keyPair generates a throwaway cosign key pair and returns (private path, public PEM).
func keyPair(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("cosign", "generate-key-pair")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "COSIGN_PASSWORD=pw")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate-key-pair: %v\n%s", err, out)
	}
	pub, _ := os.ReadFile(filepath.Join(dir, "cosign.pub"))
	return filepath.Join(dir, "cosign.key"), string(pub)
}

func evFile(t *testing.T) string {
	f := filepath.Join(t.TempDir(), "s1.jsonl")
	os.WriteFile(f, []byte(`{"seq":1}`+"\n"), 0o644)
	return f
}

func TestKeySignVerifyRoundTrip(t *testing.T) {
	needCosign(t)
	t.Setenv("COSIGN_PASSWORD", "pw")
	priv, pub := keyPair(t)
	f := evFile(t)
	if err := Sign(f, ModeKey, priv); err != nil {
		t.Fatal(err)
	}
	pol := Policy{Mode: ModeKey, PublicKeyPEM: pub}
	if _, err := Verify(f, pol); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}

	// Appending to the file (or truncating it) after signing invalidates the attestation.
	os.WriteFile(f, []byte(`{"seq":1}`+"\n"+`{"seq":2}`+"\n"), 0o644)
	if _, err := Verify(f, pol); err == nil {
		t.Error("modified file still verifies")
	}
	os.WriteFile(f, []byte(`{"seq":1}`+"\n"), 0o644)
	if _, err := Verify(f, pol); err != nil {
		t.Errorf("restoring original bytes should verify again: %v", err)
	}

	_, otherPub := keyPair(t)
	if _, err := Verify(f, Policy{Mode: ModeKey, PublicKeyPEM: otherPub}); err == nil {
		t.Error("signature verified against a different key")
	}
	os.Remove(BundlePath(f))
	if _, err := Verify(f, pol); err == nil || !strings.Contains(err.Error(), "no attestation bundle") {
		t.Errorf("missing bundle must fail: %v", err)
	}
}

func TestPolicyValidationFailsClosed(t *testing.T) {
	bad := []Policy{
		{},
		{Mode: ModeKeyless},
		{Mode: ModeKeyless, Identities: []Identity{{Issuer: "https://i", Subject: ""}}},
		{Mode: ModeKey},
		{Mode: "bogus"},
	}
	f := evFile(t)
	os.WriteFile(BundlePath(f), []byte("{}"), 0o644)
	for i, p := range bad {
		if _, err := Verify(f, p); err == nil {
			t.Errorf("policy %d verified with nothing to verify against", i)
		}
	}
}

// fakeCosign installs a script that records its arguments and exits with the given code.
func fakeCosign(t *testing.T, exit int) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "args")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\nexit " + string(rune('0'+exit)) + "\n"
	bin := filepath.Join(dir, "cosign")
	os.WriteFile(bin, []byte(script), 0o755)
	t.Setenv("GAE_COSIGN", bin)
	return log
}

func TestKeylessUsesExactIdentityAndIssuer(t *testing.T) {
	log := fakeCosign(t, 0)
	f := evFile(t)
	os.WriteFile(BundlePath(f), []byte("{}"), 0o644)
	pol := Policy{Identities: []Identity{{Issuer: "https://accounts.google.com", Subject: "dev@example.com"}}}
	who, err := Verify(f, pol)
	if err != nil || who != "dev@example.com" {
		t.Fatalf("who=%q err=%v", who, err)
	}
	b, _ := os.ReadFile(log)
	args := string(b)
	for _, want := range []string{"verify-blob", "--certificate-identity dev@example.com", "--certificate-oidc-issuer https://accounts.google.com", "--bundle " + BundlePath(f)} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
	for _, banned := range []string{"regexp", "insecure", "--key"} {
		if strings.Contains(args, banned) {
			t.Errorf("keyless verification must not use %q: %s", banned, args)
		}
	}
}

func TestKeylessTriesEachIdentityAndRejectsWhenNoneMatch(t *testing.T) {
	fakeCosign(t, 1) // every verification fails
	f := evFile(t)
	os.WriteFile(BundlePath(f), []byte("{}"), 0o644)
	pol := Policy{Identities: []Identity{{"https://i", "a@x"}, {"https://i", "b@x"}}}
	if _, err := Verify(f, pol); err == nil {
		t.Fatal("verification must fail when cosign rejects every identity")
	}
}

func TestMissingCosignFailsClosed(t *testing.T) {
	t.Setenv("GAE_COSIGN", "/nonexistent/cosign")
	f := evFile(t)
	os.WriteFile(BundlePath(f), []byte("{}"), 0o644)
	_, err := Verify(f, Policy{Identities: []Identity{{"https://i", "a@x"}}})
	if err == nil || !strings.Contains(err.Error(), "cosign not found") {
		t.Fatalf("err=%v", err)
	}
}
