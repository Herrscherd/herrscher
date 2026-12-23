package host

import (
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// EnvCapabilities carries the daemon's verb summary down to the bridge child,
// which turns it into the <capabilities> block every turn's prompt gets. It is
// handed over the environment, like the gateway pair, because only the daemon
// has the complete registry: a gateway's contributed verbs (`<gateway> channel
// read`, …) exist only where that gateway is instantiated, so a summary built
// anywhere else would be a shorter list wearing the same name.
const EnvCapabilities = "HERRSCHER_CAPABILITIES"

// CapabilityEnvPair renders the KEY=VALUE entry for a registry's summary, or ""
// when there is nothing to say. verbOf gives the facts of a verb at a path, the
// same facts the hub authorizes it with.
func CapabilityEnvPair(specs []contracts.Spec, verbOf func(path []string) authz.Verb, contributed func(family string) bool) string {
	summary := CapabilitySummary(callableSpecs(specs, verbOf, contributed))
	if summary == "" {
		return ""
	}
	return EnvCapabilities + "=" + summary
}

func callableSpecs(specs []contracts.Spec, verbOf func(path []string) authz.Verb, contributed func(family string) bool) []contracts.Spec {
	out := make([]contracts.Spec, 0, len(specs))
	for _, spec := range specs {
		if len(spec.Path) == 0 {
			continue
		}
		verb := verbOf(spec.Path)
		verb.Contributed = verb.Contributed || (contributed != nil && contributed(spec.Path[0]))
		req := authz.RequestOf(verb)
		req.Principal = authz.SessionPrincipal("any")
		ok, _ := authz.Decide(req, authz.Agent())
		if ok {
			out = append(out, spec)
		}
	}
	return out
}

// CapabilitySummary renders what the daemon dispatches, one line per family:
//
//	session: archive, close, create, info, …
//	gateway: channel post, channel read
//
// Families rather than a full usage block because this is injected into every
// turn: the point is that the agent knows the verb exists and who answers it,
// and `herrscher commands` (named in the block's intro) prints the parameters
// on demand. Sorted, so two daemons with the same build produce the same text
// and the prompt cache is not invalidated by map order.
func CapabilitySummary(specs []contracts.Spec) string {
	families := make(map[string][]string)
	var order []string
	for _, spec := range specs {
		if len(spec.Path) == 0 {
			continue
		}
		head := spec.Path[0]
		if _, seen := families[head]; !seen {
			order = append(order, head)
			families[head] = nil
		}
		if tail := strings.Join(spec.Path[1:], " "); tail != "" {
			families[head] = append(families[head], tail)
		}
	}
	sort.Strings(order)
	var lines []string
	for _, head := range order {
		verbs := families[head]
		sort.Strings(verbs)
		line := "  " + head
		if len(verbs) > 0 {
			line += ": " + strings.Join(verbs, ", ")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
