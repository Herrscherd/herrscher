package coordination

import "strings"

type workerRuntime struct {
	vendor  string
	backend string
	cmd     string
	model   string
}

func inheritedRuntime(lead Session, target Agent) workerRuntime {
	if target.Backend != "" {
		return workerRuntime{backend: target.Backend}
	}
	inherited := workerRuntime{vendor: lead.Vendor, backend: lead.Vendor}
	if target.Cmd == "" {
		inherited.cmd = lead.Cmd
	}
	return inherited
}

func splitAgentRole(toAgent, role string) (string, string, error) {
	name, slashRole, hasSlash := strings.Cut(toAgent, "/")
	switch {
	case name == "":
		return "", "", &noAgentNameError{}
	case hasSlash && slashRole == "":
		return "", "", &emptySlashRoleError{Agent: name}
	case slashRole == "" || slashRole == role:
		return name, role, nil
	case role == "":
		return name, slashRole, nil
	default:
		return "", "", &roleConflictError{Agent: name, Role: role, Slash: slashRole}
	}
}

type roleRequest struct {
	agent string
	role  string
	model string
}

func roleRuntime(lead Session, target Agent, request roleRequest) (workerRuntime, error) {
	if target.RolesErr != nil {
		return workerRuntime{}, target.RolesErr
	}
	model, declared := target.Roles[request.role]
	if !declared {
		return workerRuntime{}, &unknownWorkerRoleError{Agent: request.agent, Role: request.role}
	}
	if request.model != "" && request.model != model {
		return workerRuntime{}, &roleModelMismatchError{Agent: request.agent, Role: request.role, Requested: request.model, Mapped: model}
	}
	vendor := target.Backend
	if vendor == "" {
		vendor = lead.Vendor
	}
	if vendor == "" {
		return workerRuntime{}, &noVendorRoleError{Agent: request.agent, Role: request.role, Model: model}
	}
	return workerRuntime{vendor: vendor, backend: vendor, model: model}, nil
}
