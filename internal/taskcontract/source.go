// Package taskcontract assesses a GitHub task snapshot against a local checkout.
package taskcontract

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const maxSnapshotSize = 1 << 20

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type snapshot struct {
	URL         string `json:"url"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	BaseRefName string `json:"baseRefName"`
	BaseRefOID  string `json:"baseRefOid"`
	HeadRefOID  string `json:"headRefOid"`
	Assignees   []struct {
		Login string `json:"login"`
	} `json:"assignees"`
}

func readSnapshot(source io.Reader) (snapshot, error) {
	var s snapshot
	data, err := io.ReadAll(io.LimitReader(source, maxSnapshotSize+1))
	if err != nil {
		return s, errors.New("could not read snapshot")
	}
	if len(data) > maxSnapshotSize {
		return s, errors.New("snapshot exceeds 1 MiB")
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, errors.New("expected a GitHub issue or PR JSON snapshot")
	}
	return s, nil
}

func (s snapshot) reference() (repository string, pr bool, ok bool) {
	address, err := url.Parse(s.URL)
	if err != nil || address.Scheme != "https" || !strings.EqualFold(address.Host, "github.com") ||
		address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return "", false, false
	}
	parts := strings.Split(strings.TrimPrefix(address.Path, "/"), "/")
	if len(parts) != 4 || s.Number <= 0 || parts[3] != strconv.Itoa(s.Number) ||
		(parts[2] != "issues" && parts[2] != "pull") {
		return "", false, false
	}
	repository = strings.Join(parts[:2], "/")
	return repository, parts[2] == "pull", repositoryPattern.MatchString(repository)
}

func originRepository(remote string) string {
	var repository string
	if strings.HasPrefix(remote, "git@github.com:") {
		repository = strings.TrimPrefix(remote, "git@github.com:")
	} else {
		address, err := url.Parse(remote)
		if err != nil || !strings.EqualFold(address.Host, "github.com") ||
			(address.Scheme != "https" && address.Scheme != "ssh") {
			return ""
		}
		repository = strings.TrimPrefix(address.Path, "/")
	}
	repository = strings.TrimSuffix(repository, ".git")
	if !repositoryPattern.MatchString(repository) {
		return ""
	}
	return repository
}

func parseScope(value string) ([]string, bool) {
	if value == "" {
		return nil, false
	}
	var scope []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		name := strings.TrimSuffix(item, "/")
		if name == "" || name == "." || name == ".." || path.IsAbs(name) ||
			strings.HasPrefix(name, "../") || path.Clean(name) != name ||
			strings.ContainsAny(name, "\\:*?[]") || strings.ContainsFunc(name, unicode.IsControl) {
			return nil, false
		}
		scope = append(scope, item)
	}
	return scope, true
}

func (s snapshot) taskID(repository string) string {
	return strings.ToLower(repository) + "#" + strconv.Itoa(s.Number)
}
