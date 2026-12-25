package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const paramSalon = "salon"

var (
	errAdoptSalon      = sessionRefusalError{clitext.HostFaultAdoptSalon}
	errAdoptSalonInUse = sessionRefusalError{clitext.HostFaultAdoptSalonInUse}
	errAdoptBound      = sessionRefusalError{clitext.HostFaultAdoptBound}
)

func sessionAdoptSalonVerb(name func(string) contracts.Name, store *state.State, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name("adopt-salon"), contracts.EffectWrite, adoptSalonRun(store, sessions)).
		Role(contracts.RoleOperator).Access(authz.SessionResource).Reach(contracts.UIReachAll()).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
		ValueParam(paramSalon, clitext.CmdParamSessionAdoptSalon, true).
		ValueParam(paramFollowLvl, clitext.CmdParamSessionFollowLevel, false)
}

type adoptRequest struct {
	session string
	kind    string
	level   string
	salon   string
}

func adoptSalonRun(store *state.State, sessions *sessionTable) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		req, err := adoptRequestOf(store, input)
		if err != nil {
			return contracts.Result{}, err
		}
		if sessions.salons == nil {
			return contracts.Result{}, errFollowSalon
		}
		unlock := sessions.lockFollow(req.session)
		defer unlock()
		return adoptSalon(ctx, store, sessions, req)
	}
}

func adoptRequestOf(store *state.State, input contracts.Input) (adoptRequest, error) {
	level := valueOr(input.Get(paramFollowLvl), audience.LevelAll)
	if level != audience.LevelAll && level != audience.LevelAgreements {
		return adoptRequest{}, errFollowLevel
	}
	kind, err := knownGateway(input.Get(paramGateway))
	if err != nil {
		return adoptRequest{}, err
	}
	session := SessionSlug(input.Get(paramName))
	if linkErr := requireLinkedSession(store, session); linkErr != nil {
		return adoptRequest{}, linkErr
	}
	salon := strings.TrimSpace(input.Get(paramSalon))
	if salon == "" {
		return adoptRequest{}, errAdoptSalon
	}
	return adoptRequest{session: session, kind: kind, level: level, salon: salon}, nil
}

func adoptSalon(ctx context.Context, store *state.State, sessions *sessionTable, req adoptRequest) (contracts.Result, error) {
	if sess, _ := store.FindSession(req.session); slices.Contains(sess.Gateways, req.kind) {
		return contracts.Result{}, errAdoptBound
	}
	if checkErr := sessions.salons.CheckGatewaySalon(ctx, req.kind, req.salon); checkErr != nil {
		return contracts.Result{}, checkErr
	}
	bound, err := store.AdoptSessionGateway(req.session, req.kind, req.level, req.salon)
	if errors.Is(err, state.ErrSalonInUse) {
		return contracts.Result{}, errAdoptSalonInUse
	}
	if err != nil {
		return contracts.Result{}, err
	}
	if !bound {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: req.session}
	}
	live := sessions.Rebind(store, req.session)
	return followReply(store, req.session, followResult{Session: req.session, Gateway: req.kind, Level: req.level}, live)
}
