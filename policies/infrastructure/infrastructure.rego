package gae.authz

import rego.v1

deny contains "infrastructure changes must be applied by CI/CD, not by a local agent" if {
	input.action.type == "infra.apply"
	input.execution.channel == "local-agent"
}

deny contains "direct production changes are prohibited" if {
	input.action.type == "cloud.resource.modify"
	input.environment == "production"
}

deny contains "agents may not access production cloud resources" if {
	input.action.type == "cloud.resource.read"
	input.environment == "production"
}

approval contains msg if {
	input.action.type == "cloud.resource.modify"
	input.environment != "production"
	msg := sprintf("modifying %s requires approval", [object.get(input.action, "resource", "cloud resources")])
}
