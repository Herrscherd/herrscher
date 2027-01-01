package host

import (
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type switchedControl struct {
	gateway.SessionControl

	kind  string
	store *state.State
}

func (c switchedControl) enabled() bool {
	return c.store.GatewayEnabled(c.kind)
}

func (c switchedControl) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	if !c.enabled() {
		return contracts.Result{}, gateway.ErrStaySilent
	}
	return c.SessionControl.Dispatch(ctx, args)
}

func (c switchedControl) Create(ctx context.Context, spec gateway.CreateSession) (contracts.Result, error) {
	if !c.enabled() {
		return contracts.Result{}, gateway.ErrStaySilent
	}
	return c.SessionControl.Create(ctx, spec)
}

func (c switchedControl) Close(ctx context.Context, name string, force bool) (contracts.Result, error) {
	if !c.enabled() {
		return contracts.Result{}, gateway.ErrStaySilent
	}
	return c.SessionControl.Close(ctx, name, force)
}

func (c switchedControl) Resume(name string) error {
	if !c.enabled() {
		return gateway.ErrStaySilent
	}
	return c.SessionControl.Resume(name)
}

func (c switchedControl) Interrupt(name string) bool {
	return c.enabled() && c.SessionControl.Interrupt(name)
}

func (c switchedControl) Submit(name string, inbound gateway.Inbound) bool {
	return c.enabled() && c.SessionControl.Submit(name, inbound)
}

func (c switchedControl) Send(ctx context.Context, name string, inbound gateway.Inbound) error {
	if !c.enabled() {
		return gateway.ErrStaySilent
	}
	return c.SessionControl.Send(ctx, name, inbound)
}

func (c switchedControl) Pick(name, value string) bool {
	return c.enabled() && c.SessionControl.Pick(name, value)
}

func (c switchedControl) Repos(ctx context.Context) ([]gateway.RepoRef, error) {
	if !c.enabled() {
		return nil, gateway.ErrStaySilent
	}
	return c.SessionControl.Repos(ctx)
}

func (c switchedControl) Scrollback(name string) []gateway.ScrollbackLine {
	if !c.enabled() {
		return nil
	}
	return c.SessionControl.Scrollback(name)
}

func (c switchedControl) AgentVoices(gatewayKind string) []gateway.AgentVoice {
	directory, ok := c.SessionControl.(gateway.AgentDirectory)
	if !ok {
		return nil
	}
	return directory.AgentVoices(gatewayKind)
}

func gatewayCutOf(store *state.State) func(kind string) bool {
	return func(kind string) bool {
		return !store.GatewayEnabled(kind)
	}
}

func switchedOnSurfaces(store *state.State, surfaces []string) []string {
	return slices.DeleteFunc(slices.Clone(surfaces), func(kind string) bool { return !store.GatewayEnabled(kind) })
}

func (t *sessionTable) rebindAll(store sessionFinder) {
	for _, name := range t.Names() {
		t.Rebind(store, name)
	}
}
