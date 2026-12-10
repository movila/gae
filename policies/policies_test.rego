package gae.authz_test

import data.gae.authz
import rego.v1

mk(t, extra) := object.union(
	{
		"action": {"type": t},
		"environment": "development",
		"execution": {"channel": "local-agent"},
		"principal": {"id": "dev", "role": "developer"},
		"task": {"id": "PROJ-1"},
	},
	extra,
)

test_read_source_allowed if {
	authz.decision.result == "allow" with input as mk("file.read", {"action": {"type": "file.read", "paths": ["src/main.go"]}})
}

test_unit_tests_allowed if {
	authz.decision.result == "allow" with input as mk("test.execute", {})
}

test_env_file_denied if {
	authz.decision.result == "deny" with input as mk("file.read", {"action": {"type": "file.read", "paths": [".env"]}})
}

test_env_example_allowed if {
	authz.decision.result == "allow" with input as mk("file.read", {"action": {"type": "file.read", "paths": [".env.example"]}})
}

test_shell_cat_env_denied if {
	authz.decision.result == "deny" with input as mk("shell.execute", {"action": {"type": "shell.execute", "paths": [".env"]}})
}

test_secret_read_denied if {
	authz.decision.result == "deny" with input as mk("secret.read", {})
}

test_cannot_edit_governance_config if {
	authz.decision.result == "deny" with input as mk("file.write", {"action": {"type": "file.write", "paths": ["gae.yaml"]}})
}

test_can_read_governance_config if {
	authz.decision.result == "allow" with input as mk("file.read", {"action": {"type": "file.read", "paths": ["gae.yaml"]}})
}

test_terraform_apply_denied_locally if {
	authz.decision.result == "deny" with input as mk("infra.apply", {})
}

test_prod_modify_denied if {
	authz.decision.result == "deny" with input as mk("cloud.resource.modify", {"environment": "production"})
}

test_dev_modify_needs_approval if {
	authz.decision.result == "approval" with input as mk("cloud.resource.modify", {})
}

test_push_to_main_denied if {
	authz.decision.result == "deny" with input as mk("git.push", {"action": {"type": "git.push", "ref": "main"}})
}

test_push_feature_branch_allowed if {
	authz.decision.result == "allow" with input as mk("git.push", {"action": {"type": "git.push", "ref": "feat/x"}})
}

test_force_push_denied if {
	authz.decision.result == "deny" with input as mk("git.force_push", {})
}

test_pr_merge_needs_approval if {
	authz.decision.result == "approval" with input as mk("git.pr.merge", {})
}

test_unknown_action_default_deny if {
	authz.decision.result == "deny" with input as mk("nuke.everything", {})
}

test_unapproved_mcp_needs_approval if {
	authz.decision.result == "approval" with input as mk("mcp.call", {"action": {"type": "mcp.call", "server": "foo"}})
}

test_approved_mcp_allowed if {
	authz.decision.result == "allow" with input as mk("mcp.call", {"action": {"type": "mcp.call", "server": "foo"}})
		with data.config as {"approved_mcp_servers": {"foo"}}
}

test_task_id_required if {
	authz.decision.result == "deny" with input as mk("git.commit", {"task": {"id": ""}})
		with data.config as {"require_task_id": true}
}

test_ci_governance_change_needs_approval if {
	authz.decision.result == "approval" with input as mk("file.write", {"action": {"type": "file.write", "paths": ["gae.yaml"]}, "execution": {"channel": "ci"}})
}

test_ci_env_file_still_denied if {
	authz.decision.result == "deny" with input as mk("file.write", {"action": {"type": "file.write", "paths": [".env"]}, "execution": {"channel": "ci"}})
}

test_ci_normal_change_allowed if {
	authz.decision.result == "allow" with input as mk("file.write", {"action": {"type": "file.write", "paths": ["src/a.go"]}, "execution": {"channel": "ci"}})
}

test_agent_cannot_edit_gate_workflow if {
	authz.decision.result == "deny" with input as mk("file.write", {"action": {"type": "file.write", "paths": [".github/workflows/gae-gate.yml"]}})
}

test_agent_cannot_edit_codex_hooks if {
	authz.decision.result == "deny" with input as mk("file.write", {"action": {"type": "file.write", "paths": [".codex/hooks.json"]}})
}

test_agent_cannot_edit_codeowners if {
	authz.decision.result == "deny" with input as mk("file.write", {"action": {"type": "file.write", "paths": [".github/CODEOWNERS"]}})
}

test_agent_cannot_sign_evidence if {
	authz.decision.result == "deny" with input as mk("evidence.sign", {})
}

test_agent_cannot_edit_vendored_installer if {
	authz.decision.result == "deny" with input as mk("file.write", {"action": {"type": "file.write", "paths": [".github/gae/install.sh"]}})
}

test_ci_installer_change_needs_approval if {
	authz.decision.result == "approval" with input as mk("file.write", {"action": {"type": "file.write", "paths": [".github/gae/install.sh"]}, "execution": {"channel": "ci"}})
}
