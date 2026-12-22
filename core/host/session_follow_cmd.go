package host

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramGateway    = "gateway"
	paramFollowMode = "mode"
	paramFollowLvl  = "level"
	followMirror    = "mirror"
	followTransfer  = "transfer"
	followLevelAll  = "all"
	followAgreement = "agreements"
	followNextStart = "next-start"
	followLive      = "live"
)

var (
	errFollowMode     = sessionPRError{clitext.HostFaultFollowMode}
	errFollowLevel    = sessionPRError{clitext.HostFaultFollowLevel}
	errFollowGateway  = sessionPRError{clitext.HostFaultFollowGateway}
	errFollowUnbound  = sessionPRError{clitext.HostFaultFollowUnbound}
	errFollowUnlinked = sessionPRError{clitext.HostFaultFollowUnlinked}
	errFollowSalon    = sessionPRError{clitext.HostFaultFollowSalon}
)

type gatewaySalons interface {
	OpenGatewaySalon(ctx context.Context, kind, under, title string) (string, error)
	DiscardGatewaySalon(ctx context.Context, kind, channelID string) error
}

type followResult struct {
	Session   string            `json:"session"`
	Gateway   string            `json:"gateway"`
	Mode      string            `json:"mode,omitempty"`
	Level     string            `json:"level,omitempty"`
	Gateways  []string          `json:"gateways"`
	Levels    map[string]string `json:"levels"`
	AppliesAt string            `json:"appliesAt"`
}

func sessionFollowVerb(store *state.State, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, "follow").
		Access(nsSession, contracts.LevelWrite).Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionFollow).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
		ValueParam(paramFollowMode, clitext.CmdParamSessionFollowMode, false).
		ValueParam(paramFollowLvl, clitext.CmdParamSessionFollowLevel, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			mode := valueOr(input.Get(paramFollowMode), followMirror)
			if mode != followMirror && mode != followTransfer {
				return contracts.Result{}, errFollowMode
			}
			level := valueOr(input.Get(paramFollowLvl), followLevelAll)
			if level != followLevelAll && level != followAgreement {
				return contracts.Result{}, errFollowLevel
			}
			kind, err := knownGateway(input.Get(paramGateway))
			if err != nil {
				return contracts.Result{}, err
			}
			name := SessionSlug(input.Get(paramName))
			if linkErr := requireLinkedSession(store, name); linkErr != nil {
				return contracts.Result{}, linkErr
			}
			salon, err := sessions.openFollowSalon(ctx, store, name, kind)
			if err != nil {
				return contracts.Result{}, err
			}
			if _, err := store.FollowSessionGateway(name, kind, level, salon, mode == followTransfer); err != nil {
				sessions.discardFollowSalon(ctx, kind, salon)
				return contracts.Result{}, err
			}
			live := sessions.Rebind(store, name)
			return followReply(store, name, followResult{Session: name, Gateway: kind, Mode: mode, Level: level}, live)
		})
}

func sessionUnfollowVerb(store *state.State, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, "unfollow").
		Access(nsSession, contracts.LevelWrite).Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionUnfollow).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			kind, err := knownGateway(input.Get(paramGateway))
			if err != nil {
				return contracts.Result{}, err
			}
			name := SessionSlug(input.Get(paramName))
			if linkErr := requireLinkedSession(store, name); linkErr != nil {
				return contracts.Result{}, linkErr
			}
			released, err := store.UnfollowSessionGateway(name, kind)
			if err != nil {
				return contracts.Result{}, err
			}
			if !released {
				return contracts.Result{}, errFollowUnbound
			}
			live := sessions.Rebind(store, name)
			return followReply(store, name, followResult{Session: name, Gateway: kind}, live)
		})
}

func (t *sessionTable) openFollowSalon(ctx context.Context, store *state.State, name, kind string) (string, error) {
	sess, ok := store.FindSession(name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	if slices.Contains(sess.Gateways, kind) {
		return "", nil
	}
	if t.salons == nil {
		return "", errFollowSalon
	}
	dep, ok := t.gatewayDep(kind)
	if !ok {
		return "", errFollowGateway
	}
	return t.salons.OpenGatewaySalon(ctx, kind, gatewayChannel(dep), store.QualifiedName(name))
}

func (t *sessionTable) discardFollowSalon(ctx context.Context, kind, salon string) {
	if salon == "" || t.salons == nil {
		return
	}
	if err := t.salons.DiscardGatewaySalon(ctx, kind, salon); err != nil {
		slog.Warn("the salon of a follow that did not persist was not archived", "gateway", kind, "channel", salon, "err", err)
	}
}

func (t *sessionTable) gatewayDep(kind string) (Deps, bool) {
	for _, dep := range t.gateways {
		if dep.Gateway != nil && dep.Gateway.Manifest().Kind == kind {
			return dep, true
		}
	}
	return Deps{}, false
}

func requireLinkedSession(store *state.State, name string) error {
	sess, ok := store.FindSession(name)
	if !ok {
		return &NotFoundError{Kind: kindSession, Name: name}
	}
	if sess.Person == "" {
		return errFollowUnlinked
	}
	return nil
}

func knownGateway(raw string) (string, error) {
	kind := strings.TrimSpace(raw)
	gateways := contracts.Default.Gateways()
	for idx := range gateways {
		if gateways[idx].Manifest.Kind == kind {
			return kind, nil
		}
	}
	return "", errFollowGateway
}

func followReply(store *state.State, name string, result followResult, live bool) (contracts.Result, error) {
	sess, ok := store.FindSession(name)
	if !ok {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	result.Gateways = slices.Clone(sess.BoundGateways())
	result.Levels = gatewayLevels(sess)
	result.AppliesAt = followNextStart
	if live {
		result.AppliesAt = followLive
	}
	b, err := json.Marshal(result)
	return contracts.DataResult(string(b)), err
}

func gatewayLevels(sess state.Session) map[string]string {
	levels := make(map[string]string, len(sess.Gateways))
	for _, kind := range sess.BoundGateways() {
		levels[kind] = valueOr(sess.NotifyLevels[kind], followLevelAll)
	}
	return levels
}

func valueOr(raw, fallback string) string {
	if value := strings.TrimSpace(raw); value != "" {
		return value
	}
	return fallback
}
