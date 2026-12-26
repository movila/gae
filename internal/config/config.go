// Package config loads gae.yaml, the declarative engineering policy for a repository.
package config

import (
	"errors"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const FileName = "gae.yaml"

type Config struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		Controls yaml.Node `yaml:"controls"` // Advisory declaration validated by gae doctor.
		// Runtime attributes are established by the trusted runtime, never by the agent.
		Runtime struct {
			Environment string `yaml:"environment"`
			Principal   struct {
				ID   string `yaml:"id"`
				Role string `yaml:"role"`
			} `yaml:"principal"`
		} `yaml:"runtime"`
		Policy struct {
			ProtectedBranches  []string `yaml:"protectedBranches"`
			RequireTaskID      bool     `yaml:"requireTaskId"`
			ApprovedMCPServers []string `yaml:"approvedMcpServers"`
		} `yaml:"policy"`
		CI struct {
			// Commit-message regexes that mark a commit as agent-authored; such PRs must carry evidence.
			AgentCommitPatterns []string `yaml:"agentCommitPatterns"`
			EvidenceDir         string   `yaml:"evidenceDir"`
			// Keep approval findings visible without requiring a non-author reviewer.
			AllowApprovalWithoutReview bool `yaml:"allowApprovalWithoutReview"`
			Attestation                struct {
				Required   bool   `yaml:"required"`
				Mode       string `yaml:"mode"` // keyless (default) or key
				Identities []struct {
					Issuer  string `yaml:"issuer"`
					Subject string `yaml:"subject"`
				} `yaml:"identities"`
				PublicKey string `yaml:"publicKey"` // inline PEM for mode: key
			} `yaml:"attestation"`
		} `yaml:"ci"`
	} `yaml:"spec"`
}

var DefaultAgentPatterns = []string{
	`(?i)co-authored-by:.*(claude|codex|copilot|cursor)`,
	`(?i)generated with \[?claude code`,
	`(?im)^gae-agent:`,
}

// Default returns the configuration used when a repository has no gae.yaml.
func Default() *Config {
	c := &Config{APIVersion: "gae.dev/v1alpha1", Kind: "EngineeringPolicy"}
	c.Metadata.Name = "default"
	c.Spec.Runtime.Environment = "development"
	c.Spec.Runtime.Principal.ID = "local-developer"
	c.Spec.Runtime.Principal.Role = "developer"
	c.Spec.Policy.ProtectedBranches = []string{"main", "master"}
	c.Spec.CI.AgentCommitPatterns = DefaultAgentPatterns
	c.Spec.CI.EvidenceDir = "gae-evidence"
	return c
}

// Load reads gae.yaml from dir. found is false when the file does not exist.
func Load(dir string) (c *Config, found bool, err error) {
	return load(dir, nil)
}

func load(dir string, validate func([]byte) error) (c *Config, found bool, err error) {
	c = Default()
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if validate != nil {
		if err := validate(b); err != nil {
			return nil, true, err
		}
	}
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, true, err
	}
	if c.Spec.Runtime.Environment == "" {
		c.Spec.Runtime.Environment = "development"
	}
	if len(c.Spec.CI.AgentCommitPatterns) == 0 {
		c.Spec.CI.AgentCommitPatterns = DefaultAgentPatterns
	}
	if c.Spec.CI.EvidenceDir == "" {
		c.Spec.CI.EvidenceDir = "gae-evidence"
	}
	if len(c.Spec.Policy.ProtectedBranches) == 0 {
		c.Spec.Policy.ProtectedBranches = []string{"main", "master"}
	}
	return c, true, nil
}

// Data is the policy data document exposed to Rego as data.config.
func (c *Config) Data() map[string]any {
	mcp := make([]any, 0, len(c.Spec.Policy.ApprovedMCPServers))
	for _, s := range c.Spec.Policy.ApprovedMCPServers {
		mcp = append(mcp, s)
	}
	pb := make([]any, 0, len(c.Spec.Policy.ProtectedBranches))
	for _, s := range c.Spec.Policy.ProtectedBranches {
		pb = append(pb, s)
	}
	return map[string]any{
		"protected_branches":   pb,
		"require_task_id":      c.Spec.Policy.RequireTaskID,
		"approved_mcp_servers": mcp,
	}
}

const initTemplateHeader = `apiVersion: gae.dev/v1alpha1
kind: EngineeringPolicy
metadata:
  name: default
spec:
  runtime:
    # Established by the trusted runtime. Agents cannot edit this file (see policies/security).
    environment: development
    principal:
      id: local-developer
      role: developer
  policy:
    protectedBranches: [main, master]
`

const initTemplateFooter = `    approvedMcpServers: []
  ci:
    evidenceDir: gae-evidence        # committed session logs, produced by 'gae evidence export'
    # attestation:                   # humans sign exported evidence with Sigstore; CI verifies who signed
    #   required: true
    #   mode: keyless                # or: key (pinned inline publicKey; weaker, see README)
    #   identities:
    #     - issuer: https://accounts.google.com
    #       subject: you@example.com
    # agentCommitPatterns: commit messages matching these require evidence (defaults cover Claude/Codex/Copilot/Cursor trailers)
`

// Template is the default lightweight configuration written by gae init.
const Template = initTemplateHeader + "    requireTaskId: false\n" + initTemplateFooter

// TeamTemplate requires a task ID for agent Git commits.
const TeamTemplate = initTemplateHeader + "    requireTaskId: true\n" + initTemplateFooter
