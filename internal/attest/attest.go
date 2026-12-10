// Package attest signs and verifies evidence files with Sigstore (via the cosign CLI).
//
// The signed object is the exact bytes of an exported evidence file, so any later edit, including
// truncating the end of the log, invalidates the signature. The signer is a human identity (keyless:
// an OIDC login recorded in a Fulcio certificate and a Rekor log entry), which an agent running as
// the same OS user cannot complete without that person's credentials.
package attest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	ModeKeyless = "keyless"
	ModeKey     = "key"
)

type Identity struct {
	Issuer  string
	Subject string
}

// Policy says who may vouch for evidence.
type Policy struct {
	Mode         string
	Identities   []Identity // keyless: exact issuer + subject pairs
	PublicKeyPEM string     // key: pinned inline in gae.yaml so changing it needs governance approval
}

func cosignBin() string {
	if v := os.Getenv("GAE_COSIGN"); v != "" {
		return v
	}
	return "cosign"
}

// BundlePath is where the Sigstore bundle for an evidence file lives.
func BundlePath(file string) string { return file + ".bundle" }

// Validate rejects policies that would verify nothing, so a misconfiguration cannot silently pass.
func (p Policy) Validate() error {
	switch p.Mode {
	case "", ModeKeyless:
		if len(p.Identities) == 0 {
			return fmt.Errorf("attestation is required but no signer identities are configured (spec.ci.attestation.identities)")
		}
		for _, id := range p.Identities {
			if strings.TrimSpace(id.Issuer) == "" || strings.TrimSpace(id.Subject) == "" {
				return fmt.Errorf("every attestation identity needs both issuer and subject")
			}
		}
	case ModeKey:
		if strings.TrimSpace(p.PublicKeyPEM) == "" {
			return fmt.Errorf("attestation mode %q needs spec.ci.attestation.publicKey (inline PEM)", ModeKey)
		}
	default:
		return fmt.Errorf("unknown attestation mode %q", p.Mode)
	}
	return nil
}

func run(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, cosignBin(), args...).CombinedOutput()
	if err != nil {
		if _, lerr := exec.LookPath(cosignBin()); lerr != nil {
			return "", fmt.Errorf("cosign not found (install it, or set GAE_COSIGN): %w", lerr)
		}
		return "", fmt.Errorf("%v: %s", err, lastLine(string(out)))
	}
	return string(out), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// Verify checks file against its bundle and returns who signed it. It fails closed.
func Verify(file string, p Policy) (signer string, err error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	bundle := BundlePath(file)
	if _, err := os.Stat(bundle); err != nil {
		return "", fmt.Errorf("no attestation bundle (%s)", filepath.Base(bundle))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if p.Mode == ModeKey {
		dir, err := os.MkdirTemp("", "gae-attest-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		pub := filepath.Join(dir, "pub.pem")
		if err := os.WriteFile(pub, []byte(p.PublicKeyPEM), 0o600); err != nil {
			return "", err
		}
		// A key-signed bundle has no transparency-log entry, so that check is skipped explicitly.
		if _, err := run(ctx, "verify-blob", "--key", pub, "--bundle", bundle, "--insecure-ignore-tlog", file); err != nil {
			return "", fmt.Errorf("signature does not verify against the pinned key: %w", err)
		}
		return "pinned key", nil
	}

	var last error
	for _, id := range p.Identities {
		_, err := run(ctx, "verify-blob",
			"--certificate-identity", id.Subject,
			"--certificate-oidc-issuer", id.Issuer,
			"--bundle", bundle, file)
		if err == nil {
			return id.Subject, nil
		}
		last = err
	}
	return "", fmt.Errorf("not signed by an allowed identity: %w", last)
}

// Sign writes <file>.bundle. Keyless signing opens an interactive OIDC login, so it must be run by a person.
func Sign(file, mode, keyPath string) error {
	args := []string{"sign-blob", "--yes", "--bundle", BundlePath(file)}
	if mode == ModeKey {
		if keyPath == "" {
			return fmt.Errorf("key mode needs --key")
		}
		args = append(args, "--key", keyPath, "--use-signing-config=false", "--tlog-upload=false")
	}
	cmd := exec.Command(cosignBin(), append(args, file)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		if _, lerr := exec.LookPath(cosignBin()); lerr != nil {
			return fmt.Errorf("cosign not found (install it, or set GAE_COSIGN): %w", lerr)
		}
		return fmt.Errorf("cosign sign-blob: %w", err)
	}
	return nil
}
