package layering

const (
	untilItDeclaresItsStore = "goes when the domain declares the port it stores through"
	untilTheHostWiresIt     = "goes when the domain declares a port and the host wires the other domain to it"
)

func exemptions() map[dependency]string {
	return map[dependency]string{
		{"core/internal/supervisor", "core/internal/state"}: untilItDeclaresItsStore,

		{"core/bridge", "core/internal/agent"}: untilTheHostWiresIt,
		{"core/bridge", "core/skills"}:         untilTheHostWiresIt,
	}
}
