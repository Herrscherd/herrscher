package host

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramGateway    = "gateway"
	paramFollowMode = "mode"
	paramFollowLvl  = "level"
	followMirror    = "mirror"
	followTransfer  = "transfer"
	followNextStart = "next-start"
	followLive      = "live"
)

var (
	errFollowMode       = sessionRefusalError{clitext.HostFaultFollowMode}
	errFollowLevel      = sessionRefusalError{clitext.HostFaultFollowLevel}
	errFollowGateway    = sessionRefusalError{clitext.HostFaultFollowGateway}
	errFollowUnbound    = sessionRefusalError{clitext.HostFaultFollowUnbound}
	errFollowUnlinked   = sessionRefusalError{clitext.HostFaultFollowUnlinked}
	errFollowSalon      = sessionRefusalError{clitext.HostFaultFollowSalon}
	errFollowSalonInUse = sessionRefusalError{clitext.HostFaultFollowSalonInUse}
)

type gatewaySalons interface {
	OpenSalon(ctx context.Context, kind, under, title string, lang i18n.Language) (string, error)
	DiscardSalon(ctx context.Context, kind, channelID string) error
	CheckSalon(ctx context.Context, kind, channelID string) error
}

type followResult struct {
	Session   string            `json:"session"`
	Gateway   string            `json:"gateway"`
	Mode      string            `json:"mode,omitempty"`
	Level     string            `json:"level,omitempty"`
	Gateways  []string          `json:"gateways"`
	Levels    map[string]string `json:"levels"`
	AppliesAt string            `json:"appliesAt"`
	Warning   string            `json:"warning,omitempty"`
}

func sessionFollowLeaf(name func(string) contracts.Name, store *state.State, sessions *sessionTable, lang languageSource) contracts.LeafNode {
	return contracts.Leaf(name("follow"), contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		req, err := followRequestOf(store, input)
		if err != nil {
			return contracts.Result{}, err
		}
		return sessions.follow(ctx, store, req, lang)
	}).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()).Access(authz.SessionResource).SessionParam(paramName).AcrossPersons(true).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
		ValueParam(paramFollowMode, clitext.CmdParamSessionFollowMode, false).
		ValueParam(paramFollowLvl, clitext.CmdParamSessionFollowLevel, false)
}

func sessionUnfollowLeaf(name func(string) contracts.Name, store *state.State, sessions *sessionTable, lang languageSource) contracts.LeafNode {
	return contracts.Leaf(name("unfollow"), contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		kind, err := knownGateway(input.Get(paramGateway))
		if err != nil {
			return contracts.Result{}, err
		}
		name := SessionSlug(input.Get(paramName))
		if linkErr := requireLinkedSession(store, name); linkErr != nil {
			return contracts.Result{}, linkErr
		}
		unlock := sessions.lockFollow(name)
		defer unlock()
		sess, _ := store.FindSession(name)
		opened := sess.OpenedSalons()
		released, err := store.UnfollowSessionGateway(name, kind)
		if err != nil {
			return contracts.Result{}, err
		}
		if !released {
			return contracts.Result{}, errFollowUnbound
		}
		live := sessions.Rebind(store, name)
		warning := sessions.archiveSalons(ctx, map[string]string{kind: opened[kind]}, lang())
		return followReply(store, name, followResult{Session: name, Gateway: kind, Warning: warning}, live)
	}).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()).Access(authz.SessionResource).SessionParam(paramName).AcrossPersons(true).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true)
}

func (t *sessionTable) openFollowSalon(ctx context.Context, store *state.State, name, kind string, lang i18n.Language) (string, error) {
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
	return t.salons.OpenSalon(ctx, kind, audience.HomeChannel(dep), store.QualifiedName(name), lang)
}

func (t *sessionTable) lockFollow(name string) func() {
	followMutex := t.followLock(name)
	followMutex.Lock()
	return followMutex.Unlock
}

func (t *sessionTable) followLock(name string) *sync.Mutex {
	t.followGate.Lock()
	defer t.followGate.Unlock()
	if t.followLocks == nil {
		t.followLocks = make(map[string]*sync.Mutex)
	}
	followMutex, ok := t.followLocks[name]
	if !ok {
		followMutex = &sync.Mutex{}
		t.followLocks[name] = followMutex
	}
	return followMutex
}

func droppedSalons(store *state.State, name, kind string, transfer bool) map[string]string {
	if !transfer {
		return nil
	}
	sess, ok := store.FindSession(name)
	if !ok {
		return nil
	}
	dropped := sess.OpenedSalons()
	delete(dropped, kind)
	return dropped
}

func (t *sessionTable) archiveSalons(ctx context.Context, salons map[string]string, lang i18n.Language) string {
	failed := false
	for _, kind := range slices.Sorted(maps.Keys(salons)) {
		if salons[kind] == "" {
			continue
		}
		if !t.discardSalon(ctx, kind, salons[kind]) {
			failed = true
		}
	}
	if !failed {
		return ""
	}
	return t.messages.For(lang).Text(clitext.HostWarnSalonArchive, nil)
}

func (t *sessionTable) discardFollowSalon(ctx context.Context, kind, salon string) {
	if salon == "" {
		return
	}
	t.discardSalon(ctx, kind, salon)
}

func (t *sessionTable) discardSalon(ctx context.Context, kind, salon string) bool {
	if t.salons == nil {
		return false
	}
	if err := t.salons.DiscardSalon(ctx, kind, salon); err != nil {
		slog.Warn("the salon of a gateway was not archived", "gateway", kind, "channel", salon, "err", err)
		return false
	}
	return true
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
		levels[kind] = valueOr(sess.NotifyLevels[kind], audience.LevelAll)
	}
	return levels
}

func valueOr(raw, fallback string) string {
	if value := strings.TrimSpace(raw); value != "" {
		return value
	}
	return fallback
}

type followRequest struct {
	name  string
	kind  string
	mode  string
	level string
}

func followRequestOf(store *state.State, input contracts.Input) (followRequest, error) {
	mode := valueOr(input.Get(paramFollowMode), followMirror)
	if mode != followMirror && mode != followTransfer {
		return followRequest{}, errFollowMode
	}
	level := valueOr(input.Get(paramFollowLvl), audience.LevelAll)
	if level != audience.LevelAll && level != audience.LevelAgreements {
		return followRequest{}, errFollowLevel
	}
	kind, err := knownGateway(input.Get(paramGateway))
	if err != nil {
		return followRequest{}, err
	}
	name := SessionSlug(input.Get(paramName))
	if linkErr := requireLinkedSession(store, name); linkErr != nil {
		return followRequest{}, linkErr
	}
	return followRequest{name: name, kind: kind, mode: mode, level: level}, nil
}

func (t *sessionTable) follow(ctx context.Context, store *state.State, req followRequest, lang languageSource) (contracts.Result, error) {
	unlock := t.lockFollow(req.name)
	defer unlock()
	transfer := req.mode == followTransfer
	released := droppedSalons(store, req.name, req.kind, transfer)
	salon, err := t.openFollowSalon(ctx, store, req.name, req.kind, lang())
	if err != nil {
		return contracts.Result{}, err
	}
	openedAt := ""
	if salon != "" {
		openedAt = t.clock().UTC().Format(time.RFC3339)
	}
	bound, err := store.FollowSessionGateway(req.name, req.kind, req.level, salon, openedAt, transfer)
	if errors.Is(err, state.ErrSalonInUse) {
		return contracts.Result{}, errFollowSalonInUse
	}
	if err != nil || !bound {
		t.discardFollowSalon(ctx, req.kind, salon)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: req.name}
	}
	live := t.Rebind(store, req.name)
	warning := t.archiveSalons(ctx, released, lang())
	return followReply(store, req.name, followResult{Session: req.name, Gateway: req.kind, Mode: req.mode, Level: req.level, Warning: warning}, live)
}
