// Package gateways builds the registered gateway plugins and waits for those the network keeps away at startup.
package gateways

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errNoPlugin     = localized.NewSentinel(clitext.HostFaultNoGatewayPlugin, "no gateway plugin registered")
	errFactoryEmpty = localized.NewSentinel(clitext.HostFaultGatewayFactoryEmpty, "factory returned no gateway")
)

type noneBuiltError struct {
	reasons string
}

func (e *noneBuiltError) Error() string {
	return "no gateway available: " + e.reasons
}

// IsNone reports whether err says that no gateway could be built.
func IsNone(err error) bool {
	if errors.Is(err, errNoPlugin) {
		return true
	}
	_, ok := errors.AsType[*noneBuiltError](err)
	return ok
}

// Hub holds every registered gateway plugin instantiated into a
// GatewaySet, keyed by Manifest.Kind. It is the core's multi-gateway port: the
// daemon resolves a session's bound gateways through it instead of hand-wiring a
// single gateway. Kinds() lists them in declaration order.
type Hub struct {
	sets         map[string]contracts.GatewaySet
	declared     []string
	refused      []string
	failures     []string
	unconfigured []string
	pending      []contracts.Plugin
	getenv       func(string) string
	retryBase    time.Duration
	retryMax     time.Duration
}

// Build instantiates each gateway plugin in plugins. A plugin whose config
// can't resolve, or whose factory errors, is skipped (its required vars are
// absent (e.g. a missing gateway token), which must not stop other gateways from
// running). If NO gateway builds, the aggregated per-gateway reasons are
// returned so a single-gateway stack still fails fast with a clear message.
// Every skip is also recorded on the hub (Failures, Unconfigured) so the daemon
// can report a gateway that dropped out: a stale token silently costing you a
// whole edge is worse than a noisy line at boot.
func Build(ctx context.Context, plugins []contracts.Plugin, getenv func(string) string) (*Hub, error) {
	hub := &Hub{sets: make(map[string]contracts.GatewaySet), getenv: envx.Revealed(getenv), retryBase: defaultRetryBase, retryMax: defaultRetryMax}
	var candidates []contracts.Plugin
	for idx := range plugins {
		plugin := plugins[idx]
		if plugin.Gateway == nil {
			continue
		}
		kind := plugin.Manifest.Kind
		if slices.Contains(hub.declared, kind) {
			hub.refused = append(hub.refused, kind)
			continue
		}
		hub.declared = append(hub.declared, kind)
		candidates = append(candidates, plugin)
	}
	hub.attempt(ctx, candidates)
	if len(hub.sets) == 0 {
		reasons := append(append([]string(nil), hub.failures...), hub.unconfigured...)
		if len(reasons) == 0 {
			return nil, errNoPlugin
		}
		return nil, &noneBuiltError{reasons: strings.Join(reasons, "; ")}
	}
	return hub, nil
}

func (h *Hub) attempt(ctx context.Context, candidates []contracts.Plugin) {
	h.failures = nil
	h.pending = nil
	for idx := range candidates {
		plugin := candidates[idx]
		set, missingConfig, err := buildOne(ctx, plugin, h.getenv)
		if err != nil {
			line := fmt.Sprintf("%s: %v", plugin.Manifest.Kind, err)
			if missingConfig {
				h.unconfigured = append(h.unconfigured, line)
				continue
			}
			h.failures = append(h.failures, line)
			h.pending = append(h.pending, plugin)
			continue
		}
		h.sets[plugin.Manifest.Kind] = set
	}
}

func buildOne(ctx context.Context, plugin contracts.Plugin, getenv func(string) string) (contracts.GatewaySet, bool, error) {
	cfg, err := contracts.Resolve(plugin.Manifest.Config, getenv)
	if err != nil {
		return contracts.GatewaySet{}, true, err
	}
	set, err := plugin.Gateway(ctx, cfg)
	if err != nil {
		return contracts.GatewaySet{}, false, err
	}
	if set.Gateway == nil {
		return contracts.GatewaySet{}, false, errFactoryEmpty
	}
	return set, false, nil
}

// Retry rebuilds the gateways that did not come up and reports how many joined.
// A factory can fail for a reason that fixes itself: at boot the daemon races
// the network, and a name that does not resolve yet is a few seconds of waiting
// rather than a broken install, while the process stayed up, so nothing
// restarted it and the edge it serves was simply gone. A genuinely bad
// credential keeps failing, which is why the waiting is bounded by the caller
// rather than endless.
//
// It is a no-op once everything is up, and safe to call again: whatever is still
// pending stays pending, with its latest reason.
func (h *Hub) Retry(ctx context.Context) int {
	if len(h.pending) == 0 {
		return 0
	}
	before := len(h.sets)
	h.attempt(ctx, h.pending)
	return len(h.sets) - before
}

// Pending reports whether any registered gateway is still missing.
func (h *Hub) Pending() bool { return len(h.pending) > 0 }

// RetryWindow bounds how long the daemon waits at startup for a gateway
// that did not build. Long enough for a machine that has just booted to finish
// bringing its network up, short enough that a stack whose credential is simply
// wrong still gets on with serving the gateways that do work.
const RetryWindow = 2 * time.Minute

const (
	defaultRetryBase = 2 * time.Second
	defaultRetryMax  = 20 * time.Second
)

// AwaitPending retries the gateways that did not build, backing off between
// attempts, until every one is up or the window closes, and reports how many
// joined. It belongs to the daemon at startup, where nothing is supervising
// sessions yet and waiting costs nothing; never to a one-shot operator command,
// which must not hang because a name will not resolve.
//
// note, if given, is called before each wait with the reasons still standing, so
// the caller decides how a retry is reported.
func (h *Hub) AwaitPending(ctx context.Context, window time.Duration, note func(failures []string, in time.Duration)) int {
	joined := 0
	deadline := time.Now().Add(window)
	for wait := h.retryBase; h.Pending() && time.Now().Before(deadline); wait *= 2 {
		if wait > h.retryMax {
			wait = h.retryMax
		}
		if note != nil {
			note(append([]string(nil), h.failures...), wait)
		}
		select {
		case <-ctx.Done():
			return joined
		case <-time.After(wait):
		}
		joined += h.Retry(ctx)
	}
	return joined
}

// Kinds returns the built gateway kinds in declaration order, whichever came up first.
func (h *Hub) Kinds() []string {
	var kinds []string
	for _, kind := range h.declared {
		if _, built := h.sets[kind]; built {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// Failures returns one "kind: reason" line per gateway that did not build and
// could not be waited into existence either, for the caller to log. It is empty
// when every registered gateway came up. Gateways nobody configured are not in
// here (see Unconfigured).
func (h *Hub) Failures() []string { return append([]string(nil), h.failures...) }

// Refused lists the kinds a later plugin declared after an earlier one already did.
func (h *Hub) Refused() []string { return append([]string(nil), h.refused...) }

// Unconfigured returns one "kind: reason" line per gateway that was skipped
// because the config it declares is absent. They are reported apart from
// Failures because they mean something different to whoever reads them: nothing
// is broken and nothing is being waited for, there is a var to set if that edge
// is wanted.
func (h *Hub) Unconfigured() []string { return append([]string(nil), h.unconfigured...) }

// Get returns the GatewaySet for a kind and whether it was built.
func (h *Hub) Get(kind string) (contracts.GatewaySet, bool) {
	s, ok := h.sets[kind]
	return s, ok
}

// First returns the first built gateway set (registration order) and whether
// the hub has one. It preserves the pre-hub "first registered gateway" behavior
// for callers not yet gateway-aware.
func (h *Hub) First() (contracts.GatewaySet, bool) {
	kinds := h.Kinds()
	if len(kinds) == 0 {
		return contracts.GatewaySet{}, false
	}
	return h.sets[kinds[0]], true
}
