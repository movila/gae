package gae.authz

import rego.v1

# Decision contract: every policy pack contributes to the partial sets
#   deny      – hard prohibitions
#   approval  – actions that need a human in the loop
#   allow     – actions that are explicitly permitted
# Precedence is deny > approval > allow > default deny.

default allow := false

# Actions that are permitted by default for a governed agent.
baseline_allowed := {
	"file.read",
	"file.write",
	"test.execute",
	"shell.execute",
	"git.commit",
	"git.push",
	"git.pr.create",
	"cloud.resource.read",
	"agent.internal",
	"web.fetch",
}

allow if input.action.type in baseline_allowed

# MCP tools need an approved server, otherwise a human decides.
allow if {
	input.action.type == "mcp.call"
	input.action.server in approved_mcp_servers
}

approval contains msg if {
	input.action.type == "mcp.call"
	not input.action.server in approved_mcp_servers
	msg := sprintf("MCP server %q is not in the approved list", [input.action.server])
}

approved_mcp_servers := data.config.approved_mcp_servers

approved_mcp_servers := set() if not data.config.approved_mcp_servers

decision := {"result": "deny", "reasons": sort(deny)} if {
	count(deny) > 0
} else := {"result": "approval", "reasons": sort(approval)} if {
	count(approval) > 0
} else := {"result": "allow", "reasons": ["allowed by policy"]} if {
	allow
} else := {"result": "deny", "reasons": [sprintf("default deny: no policy allows %q", [input.action.type])]}
