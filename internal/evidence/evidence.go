// Package evidence writes and verifies tamper-evident per-session decision logs.
//
// Each entry carries the full canonical action, the decision, and a hash chaining it to the previous
// entry of the same session. With GAE_EVIDENCE_KEY set the hash is an HMAC, so entries cannot be forged
// without the key. Without a key the chain only detects accidental or naive edits: anyone who can write
// the file can recompute SHA-256. Tail truncation is not detectable by the chain alone.
package evidence

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gae-dev/gae/internal/engine"
	"github.com/gae-dev/gae/internal/normalize"
)

const (
	AlgSHA256 = "sha256"
	AlgHMAC   = "hmac-sha256"
	genesis   = "0000000000000000000000000000000000000000000000000000000000000000"
)

type Entry struct {
	Seq      int              `json:"seq"`
	Time     string           `json:"time"`
	Hook     string           `json:"hook"`
	Session  string           `json:"session"`
	Action   normalize.Action `json:"action"`
	Decision engine.Decision  `json:"decision"`
	// Correlation fields (omitted when empty so older logs keep their hashes).
	ToolUseID   string `json:"tool_use_id,omitempty"`
	TurnID      string `json:"turn_id,omitempty"`
	ToolName    string `json:"tool_name,omitempty"`
	InputDigest string `json:"input_digest,omitempty"`
	Alg         string `json:"alg"`
	Prev        string `json:"prev"`
	Hash        string `json:"hash"`
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// SessionFile is the log path for a session under dir (normally .gae/sessions).
func SessionFile(dir, session string) string {
	if session == "" {
		session = "unknown"
	}
	return filepath.Join(dir, unsafeName.ReplaceAllString(session, "_")+".jsonl")
}

func compute(e Entry, key []byte) string {
	e.Hash = ""
	b, _ := json.Marshal(e)
	if len(key) > 0 {
		m := hmac.New(sha256.New, key)
		m.Write(b)
		return hex.EncodeToString(m.Sum(nil))
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Append adds an entry to the session log, chaining it to the previous one.
func Append(dir, session string, e Entry, key []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := SessionFile(dir, session)
	unlock, err := lock(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	seq, prev := 0, genesis
	if last, err := lastEntry(path); err != nil {
		return err
	} else if last != nil {
		seq, prev = last.Seq, last.Hash
	}
	e.Seq, e.Prev, e.Session = seq+1, prev, session
	if e.Time == "" {
		e.Time = time.Now().UTC().Format(time.RFC3339)
	}
	e.Alg = AlgSHA256
	if len(key) > 0 {
		e.Alg = AlgHMAC
	}
	e.Hash = compute(e, key)
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

func lastEntry(path string) (*Entry, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n"))
	var e Entry
	if err := json.Unmarshal(lines[len(lines)-1], &e); err != nil {
		return nil, fmt.Errorf("%s: last entry unreadable (log corrupt): %w", path, err)
	}
	return &e, nil
}

// lock is a portable advisory lock; parallel tool calls in one session would otherwise fork the chain.
func lock(p string) (func(), error) {
	for i := 0; i < 100; i++ {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return func() { os.Remove(p) }, nil
		}
		if st, serr := os.Stat(p); serr == nil && time.Since(st.ModTime()) > 10*time.Second {
			os.Remove(p) // stale lock from a crashed hook
			continue
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil, fmt.Errorf("could not lock %s", p)
}

// Verify reads a session log and checks sequence, chaining, hashes and algorithm.
// When key is non-nil every entry must be an HMAC entry (a downgrade to plain SHA-256 is rejected).
func Verify(path string, key []byte) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	prev, session := genesis, ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for n := 1; sc.Scan(); n++ {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("%s:%d: unreadable entry: %w", path, n, err)
		}
		switch {
		case e.Seq != len(out)+1:
			return nil, fmt.Errorf("%s:%d: sequence %d, want %d (entry removed or reordered)", path, n, e.Seq, len(out)+1)
		case e.Prev != prev:
			return nil, fmt.Errorf("%s:%d: chain broken (prev hash mismatch)", path, n)
		case session != "" && e.Session != session:
			return nil, fmt.Errorf("%s:%d: entry from a different session", path, n)
		case len(key) > 0 && e.Alg != AlgHMAC:
			return nil, fmt.Errorf("%s:%d: unsigned entry (alg %q) but a signing key is required", path, n, e.Alg)
		case len(key) == 0 && e.Alg == AlgHMAC:
			return nil, fmt.Errorf("%s:%d: entry is HMAC-signed but no GAE_EVIDENCE_KEY is available to verify it", path, n)
		case e.Alg != AlgHMAC && e.Alg != AlgSHA256:
			return nil, fmt.Errorf("%s:%d: unknown alg %q", path, n, e.Alg)
		}
		want := compute(e, key)
		if !hmac.Equal([]byte(want), []byte(e.Hash)) {
			return nil, fmt.Errorf("%s:%d: hash mismatch (entry modified)", path, n)
		}
		session, prev = e.Session, e.Hash
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: empty evidence file", path)
	}
	return out, nil
}

// Key returns the signing key from the environment, or nil.
func Key() []byte {
	if k := os.Getenv("GAE_EVIDENCE_KEY"); k != "" {
		return []byte(k)
	}
	return nil
}
