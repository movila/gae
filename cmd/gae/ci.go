package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/movila/gae/internal/attest"
	"github.com/movila/gae/internal/ci"
	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/evidence"
	"github.com/movila/gae/internal/normalize"
	"github.com/movila/gae/internal/workspace"
)

// cmdCI is the hard gate for pull requests. Exit 0 = pass, 1 = fail (so it works as a required check).
func cmdCI(args []string) error {
	if len(args) < 1 || args[0] != "check" {
		return fmt.Errorf("usage: gae ci check --base REF [--head REF] [--author LOGIN] [--reviews FILE]")
	}
	fl := flag.NewFlagSet("ci check", flag.ExitOnError)
	base := fl.String("base", "", "base ref the PR targets, e.g. origin/main (required)")
	head := fl.String("head", "HEAD", "head ref")
	author := fl.String("author", "", "PR author login (their own approval does not count)")
	reviews := fl.String("reviews", "", "JSON file from the GitHub 'list reviews' API")
	pol := fl.String("policies", "", "policy directory")
	asJSON := fl.Bool("json", false, "print the report as JSON")
	noEvidence := fl.Bool("no-evidence", false, "skip evidence checks")
	_ = fl.Parse(args[1:])
	if *base == "" {
		return fmt.Errorf("--base is required")
	}
	ws, err := workspace.Resolve(".")
	if err != nil {
		return err
	}
	cfg, _, err := config.Load(ws.Root)
	if err != nil {
		return err
	}
	e, err := engine.New(context.Background(), *pol, cfg.Data())
	if err != nil {
		return err
	}
	files, err := ci.ChangedFiles(ws.Root, *base, *head)
	if err != nil {
		return err
	}
	rs, err := ci.LoadReviews(*reviews)
	if err != nil {
		return err
	}
	rt := normalize.Runtime{Config: cfg}
	rep, err := ci.Check(context.Background(), e, rt, files, rs, *author)
	if err != nil {
		return err
	}
	if !*noEvidence {
		agentCommits, err := ci.AgentCommits(ws.Root, *base, *head, cfg.Spec.CI.AgentCommitPatterns)
		if err != nil {
			return err
		}
		staging, err := os.MkdirTemp("", "gae-ci-evidence-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(staging)
		evFiles, err := ci.StageEvidence(ws.Root, *head, cfg.Spec.CI.EvidenceDir, staging, files, cfg.Spec.CI.Attestation.Required)
		if err != nil {
			return err
		}
		var verify func(string) (string, error)
		if at := cfg.Spec.CI.Attestation; at.Required {
			pol := attest.Policy{Mode: at.Mode, PublicKeyPEM: at.PublicKey}
			for _, id := range at.Identities {
				pol.Identities = append(pol.Identities, attest.Identity{Issuer: id.Issuer, Subject: id.Subject})
			}
			if err := pol.Validate(); err != nil {
				return err // misconfigured attestation must fail the gate, not skip the check
			}
			verify = func(f string) (string, error) { return attest.Verify(f, pol) }
		}
		rep = rep.WithEvidence(ci.CheckEvidence(context.Background(), e, evFiles, evidence.Key(), agentCommits, verify))
	}
	if *asJSON {
		out, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Print(rep.Markdown())
	}
	if p := os.Getenv("GITHUB_STEP_SUMMARY"); p != "" {
		if f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			_, _ = f.WriteString(rep.Markdown())
			f.Close()
		}
	}
	if !rep.Pass {
		return fmt.Errorf("CI gate rejected the change")
	}
	return nil
}
