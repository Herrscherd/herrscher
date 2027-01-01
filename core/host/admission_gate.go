package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/access/pluginwrites"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

func roleRefusals() admission.Refusals {
	return admission.NewRefusals(
		[]error{devicescmd.ErrNeedsRoles, organisationcmd.ErrPersonNeedsOperator, connectioncmd.ErrNeedsOperator},
		[]error{accesscmd.ErrNeedsLocal},
	)
}

func choiceVerbs() admission.ChoiceVerbs {
	return admission.ChoiceVerbs{Pick: []string{nsSession, verbPick}, Send: []string{nsSession, verbSend}}
}

type frontDoor struct {
	hostVoice

	store        *state.State
	reg          *cli.Registry
	sessions     *sessionTable
	gateways     []Deps
	writes       config.PluginWrites
	connectors   *connectorcmd.Mounted
	accessAsked  func(questionID string) bool
	asked        *consent.Broker
	approvals    *approvaldesk.Desk
	selfRestarts *admission.Restarts
	budget       *budget.Budget
}

func newFrontDoor(voice hostVoice, needs hubNeeds) *frontDoor {
	return &frontDoor{
		hostVoice:    voice,
		store:        needs.store,
		reg:          needs.reg,
		sessions:     needs.sessions,
		gateways:     needs.gateways,
		writes:       needs.writes,
		connectors:   needs.connectors,
		accessAsked:  needs.accessAsked,
		asked:        needs.asked,
		approvals:    needs.approvals,
		selfRestarts: needs.selfRestarts,
		budget:       needs.budget,
	}
}

func (d *frontDoor) gate() *admission.Gate {
	return admission.New(admission.Needs{
		Commands:      d.reg,
		VerbOf:        func(path []string) authz.Verb { return verbFacts(d.reg.Index(), d.writes, path) },
		People:        accessview.Of(d.store),
		DeclaresOwner: d.declaresOwner,
		LinkFailed: func(identity string, err error) {
			warnLiveCaused(d.messages, d.warnings, d.languages.operator, err, clitext.WarnOwnerLinkFailed, map[string]any{clitext.ParamName: identity})
		},
		Refusals:  roleRefusals(),
		Check:     d.checkCall,
		Canonical: d.connectors.Subject,
		Choices:   choiceVerbs(),
		Questions: connectionQuestions{asked: d.accessAsked},
		Consent:   d.asked,
		Waiting:   d.approvals,
		Restarts:  d.selfRestarts,
		Announce:  d.announce,
	})
}

func verbFacts(index cli.CommandIndex, writes config.PluginWrites, path []string) authz.Verb {
	return pluginwrites.Apply(index.Verb(path), writes)
}

func newSelfRestarts(store *state.State) *admission.Restarts {
	return admission.NewRestarts(store, time.Now)
}

func (d *frontDoor) declaresOwner(identity string) bool {
	return slices.ContainsFunc(d.gateways, func(gatewayDeps Deps) bool {
		return gatewayDeps.Gateway != nil && gateway.OwnerIdentityOf(gatewayDeps.Gateway) == identity
	})
}

func (d *frontDoor) checkCall(ctx context.Context, call admission.Call) error {
	if strings.Join(call.Path, " ") == "approve rule" && approvecmd.NamesNoRule(call.Input) {
		return approvecmd.ErrNoRuleNamed
	}
	if call.Principal.Session == "" {
		return nil
	}
	return d.guardSessionCall(ctx, call.Principal.Session, call.Path, call.Input, call.Args)
}

func (d *frontDoor) authorize(ctx context.Context, args []string) (admission.Grant, error) {
	grant, err := d.gate().Authorize(ctx, args)
	return grant, d.localized(err)
}

func (d *frontDoor) admitSpeaker(ctx context.Context, verb, name string) (bool, error) {
	guest, err := d.gate().Speaker(ctx, []string{nsSession, verb, "--" + paramName, name})
	return guest, d.localized(err)
}

func (d *frontDoor) admitChat(ctx context.Context, name string) error {
	guest, err := d.admitSpeaker(ctx, verbSend, name)
	if err == nil && guest && !d.gate().GuestMayReach(name) {
		err = d.localized(admission.ErrIdentityUnlinked)
	}
	return d.accessRefused(ctx, name, err)
}

func (d *frontDoor) admitCreate(ctx context.Context, name string) (bool, error) {
	guest, err := d.admitSpeaker(ctx, verbCreate, name)
	return guest, d.accessRefused(ctx, name, err)
}

func (d *frontDoor) admitTranscriptRead(ctx context.Context, name string) error {
	_, err := d.authorize(ctx, []string{nsSession, "log", "--" + paramName, name})
	return err
}

func (d *frontDoor) mayWatchEvents(principal authz.Principal) bool {
	return d.gate().MayRun(principal, []string{nsSession, sessioncmd.VerbWatch})
}

func (d *frontDoor) refusedDispatch(ctx context.Context, args []string, err error) error {
	return d.accessRefused(ctx, d.gate().Target(args), err)
}

func (d *frontDoor) accessRefused(ctx context.Context, session string, err error) error {
	return d.chat().Refused(ctx, session, err)
}

func (d *frontDoor) chat() admission.Chat {
	return admission.Chat{
		Messages: d.messages,
		Language: d.languages.ofSession,
		Refusals: roleRefusals(),
	}
}

func (d *frontDoor) refusedTakenName(ctx context.Context, err error) error {
	if _, converted := errors.AsType[*cli.AccessRefusedError](err); converted {
		return err
	}
	taken, found := errors.AsType[*lifecycle.ExistsError](err)
	if !found || !admission.FromChat(ctx) {
		return err
	}
	owner := d.store.PersonOfSession(taken.Name)
	if owner != "" && owner == accessview.Of(d.store).Acting(authz.PrincipalFrom(ctx)) {
		return err
	}
	return d.chat().Hidden(ctx, taken.Name, clitext.AccessRefusalNameTaken, err)
}
