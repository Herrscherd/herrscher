package agent

import (
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

// UnknownBotGatewayError reports a gateway that does not run here, with the gateways that do.
type UnknownBotGatewayError struct {
	Gateway  string
	Gateways []string
}

func (e *UnknownBotGatewayError) Error() string {
	return fmt.Sprintf("bot gateway %q does not run here", e.Gateway)
}

// BotRule reads how an agent answers on a gateway.
func (r *Roster) BotRule(name, gateway string) (bots.Rule, error) {
	if _, found := r.needs.Store.Get(name); !found {
		return bots.Rule{}, &NotFoundError{Name: name}
	}
	return r.needs.Store.BotRule(name, gateway)
}

// SetBotRule writes how an agent answers on a gateway that runs, and drops the voices read before.
func (r *Roster) SetBotRule(name, gateway string, rule bots.Rule) error {
	defer r.needs.Voices.InvalidateVoices()
	if _, found := r.needs.Store.Get(name); !found {
		return &NotFoundError{Name: name}
	}
	if err := r.KnownBotGateway(gateway); err != nil {
		return err
	}
	return r.needs.Store.SetBotRule(name, gateway, rule)
}

// KnownBotGateway returns an UnknownBotGatewayError when no running gateway has that kind.
func (r *Roster) KnownBotGateway(gateway string) error {
	gateways := r.needs.Gateways()
	if !slices.Contains(gateways, gateway) {
		return &UnknownBotGatewayError{Gateway: gateway, Gateways: gateways}
	}
	return nil
}

// BotGateways lists, sorted, the gateways on which an agent has its own bot or a rule file.
func (r *Roster) BotGateways(name string) ([]string, error) {
	files, err := r.needs.Store.BotGateways(name)
	if err != nil {
		return nil, err
	}
	gateways := append(r.needs.Voices.HeldGateways(name), files...)
	slices.Sort(gateways)
	return slices.Compact(gateways), nil
}

// BotAnswers counts the messages an agent accepted on a gateway over the last week.
func (r *Roster) BotAnswers(name, gateway string) (int, error) {
	ledger, err := r.needs.Store.BotLedger(name, gateway)
	if err != nil {
		return 0, err
	}
	return ledger.Count()
}
