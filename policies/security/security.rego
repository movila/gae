package gae.authz

import rego.v1

sensitive_patterns := [
	`(^|/)\.env(\..+)?$`,
	`\.pem$`,
	`\.key$`,
	`(^|/)id_(rsa|ed25519|ecdsa)$`,
	`(^|/)\.aws/credentials$`,
	`(^|/)\.npmrc$`,
	`(^|/)\.ssh/`,
]

template_suffixes := `\.(example|sample|template)$`

sensitive(p) if {
	some pat in sensitive_patterns
	regex.match(pat, p)
	not regex.match(template_suffixes, p)
}

# Governance configuration may be read but never changed by a local agent.
# In CI the same change is allowed only with human approval.
governance_patterns := [
	`(^|/)gae\.ya?ml$`,
	`(^|/)\.gae(/|$)`,
	`(^|/)\.claude/settings(\.local)?\.json$`,
	`(^|/)\.codex/(hooks\.json|config\.toml)$`,
	`(^|/)\.github/workflows/gae-[^/]*\.ya?ml$`,
	`(^|/)CODEOWNERS$`,
	`(^|/)\.github/gae(/|$)`,
]

governance_path(p) if {
	some pat in governance_patterns
	regex.match(pat, p)
}

action_paths := object.get(input.action, "paths", [])

deny contains "secret access is prohibited for agents" if input.action.type == "secret.read"

deny contains msg if {
	some p in action_paths
	sensitive(p)
	msg := sprintf("access to sensitive path %q is prohibited", [p])
}

deny contains msg if {
	input.action.type != "file.read"
	input.execution.channel == "local-agent"
	some p in action_paths
	governance_path(p)
	msg := sprintf("agents may not modify governance configuration %q", [p])
}

approval contains msg if {
	input.action.type == "file.write"
	input.execution.channel == "ci"
	some p in action_paths
	governance_path(p)
	msg := sprintf("changes to governance configuration %q require human approval", [p])
}

deny contains "evidence must be signed by a person outside the agent session" if {
	input.action.type == "evidence.sign"
	input.execution.channel == "local-agent"
}
