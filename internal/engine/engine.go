// Package engine evaluates canonical GAE actions against Rego policy packs using embedded OPA.
package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/open-policy-agent/opa/v1/rego"
	"github.com/open-policy-agent/opa/v1/storage/inmem"

	"github.com/gae-dev/gae/policies"
)

type Result string

const (
	Allow    Result = "allow"
	Deny     Result = "deny"
	Approval Result = "approval"
)

type Decision struct {
	Result  Result   `json:"result"`
	Reasons []string `json:"reasons"`
}

// Severity orders results so several decisions can be combined (deny wins).
func (r Result) severity() int {
	switch r {
	case Deny:
		return 2
	case Approval:
		return 1
	}
	return 0
}

// Worst returns the most restrictive of the decisions, merging reasons of that level.
func Worst(ds []Decision) Decision {
	out := Decision{Result: Allow, Reasons: []string{"allowed by policy"}}
	for _, d := range ds {
		switch {
		case d.Result.severity() > out.Result.severity():
			out = Decision{Result: d.Result, Reasons: append([]string(nil), d.Reasons...)}
		case d.Result.severity() == out.Result.severity() && d.Result != Allow:
			out.Reasons = append(out.Reasons, d.Reasons...)
		}
	}
	return out
}

type Engine struct {
	query rego.PreparedEvalQuery
}

// New compiles the policy packs. If policyDir is empty the embedded packs are used.
// data is exposed to policies as data.config.
func New(ctx context.Context, policyDir string, config map[string]any) (*Engine, error) {
	opts := []func(*rego.Rego){
		rego.Query("data.gae.authz.decision"),
		rego.Store(inmem.NewFromObject(map[string]any{"config": config})),
	}
	var count int
	add := func(name string, src []byte) {
		opts = append(opts, rego.Module(name, string(src)))
		count++
	}
	if policyDir == "" {
		err := fs.WalkDir(policies.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !isPolicy(p) {
				return err
			}
			b, err := policies.FS.ReadFile(p)
			if err == nil {
				add(p, b)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	} else {
		err := filepath.WalkDir(policyDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !isPolicy(p) {
				return err
			}
			b, err := os.ReadFile(p)
			if err == nil {
				add(p, b)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	if count == 0 {
		return nil, fmt.Errorf("no policies found")
	}
	q, err := rego.New(opts...).PrepareForEval(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile policies: %w", err)
	}
	return &Engine{query: q}, nil
}

func isPolicy(p string) bool {
	return strings.HasSuffix(p, ".rego") && !strings.HasSuffix(p, "_test.rego")
}

// Evaluate returns the decision for one canonical action document.
func (e *Engine) Evaluate(ctx context.Context, action any) (Decision, error) {
	raw, err := json.Marshal(action)
	if err != nil {
		return Decision{}, err
	}
	var input any
	if err := json.Unmarshal(raw, &input); err != nil {
		return Decision{}, err
	}
	rs, err := e.query.Eval(ctx, rego.EvalInput(input))
	if err != nil {
		return Decision{}, err
	}
	if len(rs) == 0 || len(rs[0].Expressions) == 0 {
		return Decision{}, fmt.Errorf("policy produced no decision")
	}
	b, _ := json.Marshal(rs[0].Expressions[0].Value)
	var d Decision
	if err := json.Unmarshal(b, &d); err != nil {
		return Decision{}, err
	}
	return d, nil
}
