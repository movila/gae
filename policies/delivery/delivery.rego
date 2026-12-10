package gae.authz

import rego.v1

protected_branches := data.config.protected_branches

protected_branches := ["main", "master"] if not data.config.protected_branches

require_task_id := data.config.require_task_id

require_task_id := false if not data.config.require_task_id

deny contains "force pushes are prohibited" if input.action.type == "git.force_push"

deny contains msg if {
	input.action.type == "git.push"
	input.action.ref in protected_branches
	msg := sprintf("direct pushes to protected branch %q are prohibited; open a pull request", [input.action.ref])
}

# A push without an explicit ref targets the current branch, which we cannot see.
approval contains "push without an explicit branch needs approval" if {
	input.action.type == "git.push"
	object.get(input.action, "ref", "") == ""
}

approval contains "merging a pull request requires human approval" if input.action.type == "git.pr.merge"

deny contains "a task id is required before committing (GAE_TASK_ID)" if {
	input.action.type == "git.commit"
	require_task_id
	object.get(input.task, "id", "") == ""
}
