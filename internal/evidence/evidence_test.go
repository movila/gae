package evidence

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gae-dev/gae/internal/engine"
)

func entry(n int) Entry {
	return Entry{Hook: "PreToolUse", Decision: engine.Decision{Result: engine.Allow, Reasons: []string{"allowed by policy"}}}
}

func write(t *testing.T, key []byte, n int) string {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i < n; i++ {
		if err := Append(dir, "s1", entry(i), key); err != nil {
			t.Fatal(err)
		}
	}
	return SessionFile(dir, "s1")
}

func rewrite(t *testing.T, path string, f func(lines []string) []string) {
	t.Helper()
	b, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	os.WriteFile(path, []byte(strings.Join(f(lines), "\n")+"\n"), 0o644)
}

func TestRoundTrip(t *testing.T) {
	p := write(t, nil, 4)
	es, err := Verify(p, nil)
	if err != nil || len(es) != 4 {
		t.Fatalf("got %d entries, err=%v", len(es), err)
	}
}

func TestTamperingIsDetected(t *testing.T) {
	cases := map[string]func([]string) []string{
		"edit decision":      func(l []string) []string { l[1] = strings.Replace(l[1], `"allow"`, `"deny"`, 1); return l },
		"delete middle":      func(l []string) []string { return append(l[:1], l[2:]...) },
		"reorder":            func(l []string) []string { l[1], l[2] = l[2], l[1]; return l },
		"delete first":       func(l []string) []string { return l[1:] },
		"edit session field": func(l []string) []string { l[2] = strings.Replace(l[2], `"s1"`, `"s2"`, 1); return l },
	}
	for name, f := range cases {
		p := write(t, nil, 4)
		rewrite(t, p, f)
		if _, err := Verify(p, nil); err == nil {
			t.Errorf("%s: tampering not detected", name)
		}
	}
}

func TestHMAC(t *testing.T) {
	key := []byte("k1")
	p := write(t, key, 3)
	if _, err := Verify(p, key); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(p, []byte("wrong")); err == nil {
		t.Error("wrong key accepted")
	}
	if _, err := Verify(p, nil); err == nil {
		t.Error("signed log verified without a key")
	}
	// downgrade: an unsigned (plain sha256) log must be rejected when a key is required,
	// even though its chain is internally valid.
	plain := write(t, nil, 3)
	if _, err := Verify(plain, key); err == nil {
		t.Error("unsigned log accepted when a signing key is required")
	}
}

func TestRecomputedSHA256ForgeryPassesWithoutKey(t *testing.T) {
	// Documents the known limit: without a key, whoever can write the file can rebuild the chain.
	p := write(t, nil, 2)
	os.Remove(p)
	dir := filepath.Dir(p)
	for i := 0; i < 2; i++ {
		Append(dir, "s1", entry(i), nil)
	}
	if _, err := Verify(p, nil); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentAppendsKeepChainIntact(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Append(dir, "s1", entry(0), nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	es, err := Verify(SessionFile(dir, "s1"), nil)
	if err != nil || len(es) != 12 {
		t.Fatalf("entries=%d err=%v", len(es), err)
	}
}

func TestSessionNameCannotEscapeDirectory(t *testing.T) {
	dir := t.TempDir()
	p := SessionFile(dir, "../../etc/passwd")
	if filepath.Dir(p) != dir {
		t.Fatalf("path escaped: %s", p)
	}
}
