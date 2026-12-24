package layering

const (
	untilItDeclaresItsStore = "goes when the domain declares the port it stores through"
	untilManagerIsSplit     = "goes when each command of manager joins its domain"
	untilTheHostWiresIt     = "goes when the domain declares a port and the host wires the other domain to it"
)

func exemptions() map[dependency]string {
	return map[dependency]string{
		{"core/internal/agent", "core/internal/state"}:        untilItDeclaresItsStore,
		{"core/internal/issuetrigger", "core/internal/state"}: untilItDeclaresItsStore,
		{"core/internal/mcpregistry", "core/internal/state"}:  untilItDeclaresItsStore,
		{"core/internal/supervisor", "core/internal/state"}:   untilItDeclaresItsStore,
		{"core/internal/transcripts", "core/internal/state"}:  untilItDeclaresItsStore,
		{"core/sessionturns", "core/internal/state"}:          untilItDeclaresItsStore,

		{"core/internal/manager", "core/internal/agent"}:       untilManagerIsSplit,
		{"core/internal/manager", "core/internal/approval"}:    untilManagerIsSplit,
		{"core/internal/manager", "core/internal/forge"}:       untilManagerIsSplit,
		{"core/internal/manager", "core/internal/mcpregistry"}: untilManagerIsSplit,
		{"core/internal/manager", "core/internal/state"}:       untilManagerIsSplit,
		{"core/internal/manager", "core/internal/worktree"}:    untilManagerIsSplit,
		{"core/internal/manager", "core/usage"}:                untilManagerIsSplit,

		{"core/bridge", "core/internal/agent"}:               untilTheHostWiresIt,
		{"core/bridge", "core/skills"}:                       untilTheHostWiresIt,
		{"core/internal/mcpregistry", "core/internal/agent"}: untilTheHostWiresIt,
		{"core/internal/mcpweight", "core/internal/agent"}:   untilTheHostWiresIt,
		{"core/service", "core/internal/supervisor"}:         untilTheHostWiresIt,
		{"core/service", "core/scope"}:                       untilTheHostWiresIt,
	}
}
