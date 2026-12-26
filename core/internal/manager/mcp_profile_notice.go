package manager

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func mcpProfileNotice(selection agent.MCPSelection) (contracts.Notice, bool) {
	if !selection.Applied {
		return contracts.Notice{}, false
	}
	role := contracts.Text(roleParam, selection.Role)
	kept, dropped := strings.Join(selection.Kept, ", "), strings.Join(selection.Dropped, ", ")
	switch {
	case len(selection.Kept) == 0 && len(selection.Dropped) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileNone, Args: []contracts.Arg{role}}, true
	case len(selection.Kept) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileKeptNone, Args: []contracts.Arg{role, contracts.Text(droppedParam, dropped)}}, true
	case len(selection.Dropped) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileDroppedNone, Args: []contracts.Arg{role, contracts.Text(keptParam, kept)}}, true
	}
	return contracts.Notice{Code: contracts.CodeSessionMCPProfile, Args: []contracts.Arg{role, contracts.Text(keptParam, kept), contracts.Text(droppedParam, dropped)}}, true
}
