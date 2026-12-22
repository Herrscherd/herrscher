package host

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const paramSalon = "salon"

var (
	errAdoptSalon      = sessionPRError{clitext.HostFaultAdoptSalon}
	errAdoptSalonInUse = sessionPRError{clitext.HostFaultAdoptSalonInUse}
	errAdoptBound      = sessionPRError{clitext.HostFaultAdoptBound}
)

func sessionAdoptSalonVerb(name func(string) contracts.Name, store *state.State, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name("adopt-salon"), contracts.EffectWrite, adoptSalonRun(store, sessions)).
		Access(sessionResource).Reach(contracts.UIReachAll()).Help(clitext.CmdHelpSessionAdoptSalon).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
		ValueParam(paramSalon, clitext.CmdParamSessionAdoptSalon, true).
		ValueParam(paramFollowLvl, clitext.CmdParamSessionFollowLevel, false)
}

func adoptSalonRun(store *state.State, sessions *sessionTable) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		level := valueOr(input.Get(paramFollowLvl), followLevelAll)
		if level != followLevelAll && level != followAgreement {
			return contracts.Result{}, errFollowLevel
		}
		kind, err := knownGateway(input.Get(paramGateway))
		if err != nil {
			return contracts.Result{}, err
		}
		session := SessionSlug(input.Get(paramName))
		if linkErr := requireLinkedSession(store, session); linkErr != nil {
			return contracts.Result{}, linkErr
		}
		salon := strings.TrimSpace(input.Get(paramSalon))
		if salon == "" {
			return contracts.Result{}, errAdoptSalon
		}
		if sessions.salons == nil {
			return contracts.Result{}, errFollowSalon
		}
		unlock := sessions.lockFollow(session)
		defer unlock()
		if sess, _ := store.FindSession(session); slices.Contains(sess.Gateways, kind) {
			return contracts.Result{}, errAdoptBound
		}
		if store.SalonInUse(salon, session) {
			return contracts.Result{}, errAdoptSalonInUse
		}
		if err := sessions.salons.CheckGatewaySalon(ctx, kind, salon); err != nil {
			return contracts.Result{}, err
		}
		bound, err := store.AdoptSessionGateway(session, kind, level, salon)
		if err != nil {
			return contracts.Result{}, err
		}
		if !bound {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: session}
		}
		live := sessions.Rebind(store, session)
		return followReply(store, session, followResult{Session: session, Gateway: kind, Level: level}, live)
	}
}
