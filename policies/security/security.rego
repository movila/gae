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

# Directories that hold governance files, and globs inside them. Reading or listing them is fine; a
# command that removes, moves or overwrites can take the governance files with it.
governance_parent_patterns := [
	`(^|/)\.(claude|codex)/?$`,
	`(^|/)\.github(/workflows)?/?$`,
	`(^|/)\.(claude|codex|github(/workflows)?)/[^/]*[*?\[{]`,
]

destructive_verbs := `(rm|rmdir|mv|cp|rsync|ln|chmod|chown|shred|truncate)`

# Anchored to where a command can start, so the same words inside a message do not count.
destructive_patterns := [
	sprintf(`^[({ ]*((sudo|env|command|xargs|nohup|time|do|then|else)\s+|[A-Za-z_]\w*=\S*\s+)*(\S*/)?%s(\s|$)`, [destructive_verbs]),
	sprintf("(\\$\\(|`|<\\(|-exec\\s+)\\s*%s(\\s|$)", [destructive_verbs]),
	`\s-delete(\s|$)`,
	`^[({ ]*git(\s+-C\s+\S+)?\s+(add|rm|mv|clean|checkout|restore)(\s|$)`,
]

destructive(command) if {
	some pat in destructive_patterns
	regex.match(pat, command)
}

# A simple two-operand recursive copy only writes its destination. Keep the source in
# action_paths so the sensitive-path and exact governance-path rules still inspect it.
copy_source(command, p) if {
	parts := regex.find_all_string_submatch_n(`^cp[ \t]+-[Rr][ \t]+([A-Za-z0-9_./-]+)[ \t]+([A-Za-z0-9_./-]+)$`, command, 1)
	p == parts[0][1]
	p != parts[0][2]
}

deny contains msg if {
	input.execution.channel == "local-agent"
	command := object.get(input.action, "command", "")
	destructive(command)
	some p in action_paths
	not copy_source(command, p)
	some pat in governance_parent_patterns
	regex.match(pat, p)
	msg := sprintf("agents may not modify governance configuration %q", [p])
}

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
