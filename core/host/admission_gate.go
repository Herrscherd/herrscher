package host

import (
	"context"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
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

func (h *hub) gate() *admission.Gate {
	return admission.New(admission.Needs{
		Commands:      h.reg,
		VerbOf:        func(path []string) authz.Verb { return verbFacts(h.reg.Index(), h.writes, path) },
		People:        accessview.Of(h.st),
		DeclaresOwner: h.declaresOwner,
		LinkFailed: func(identity string, err error) {
			warnLiveCaused(h.messages, h.warnings, h.textLanguage(), err, clitext.WarnOwnerLinkFailed, map[string]any{clitext.ParamName: identity})
		},
		Refusals:  roleRefusals(),
		Check:     h.checkCall,
		Canonical: h.connectors.subject,
		Choices:   choiceVerbs(),
		Questions: connectionQuestions{asked: h.accessAsked},
		Consent:   h.asked,
		Waiting:   h.approvals,
		Restarts:  h.selfRestarts,
		Announce:  h.announce,
	})
}

func verbFacts(index cli.CommandIndex, writes config.PluginWrites, path []string) authz.Verb {
	return withPluginWrites(index.Verb(path), writes)
}

func newSelfRestarts(store *state.State) *admission.Restarts {
	return admission.NewRestarts(store, time.Now)
}

func (h *hub) declaresOwner(identity string) bool {
	return slices.ContainsFunc(h.gws, func(gateway Deps) bool {
		return gateway.Gateway != nil && contracts.OwnerIdentityOf(gateway.Gateway) == identity
	})
}

func (h *hub) checkCall(ctx context.Context, call admission.Call) error {
	if strings.Join(call.Path, " ") == "approve rule" && approvecmd.NamesNoRule(call.Input) {
		return approvecmd.ErrNoRuleNamed
	}
	if call.Principal.Session == "" {
		return nil
	}
	return h.guardSessionCall(ctx, call.Principal.Session, call.Path, call.Input, call.Args)
}

func (h *hub) authorize(ctx context.Context, args []string) (admission.Grant, error) {
	grant, err := h.gate().Authorize(ctx, args)
	return grant, h.localized(err)
}

func (h *hub) admitSpeaker(ctx context.Context, verb, name string) (bool, error) {
	guest, err := h.gate().Speaker(ctx, []string{nsSession, verb, "--" + paramName, name})
	return guest, h.localized(err)
}

func (h *hub) admitChat(ctx context.Context, name string) error {
	guest, err := h.admitSpeaker(ctx, verbSend, name)
	if err == nil && guest && !h.gate().GuestMayReach(name) {
		err = h.localized(admission.ErrIdentityUnlinked)
	}
	return h.accessRefused(ctx, name, err)
}

func (h *hub) admitCreate(ctx context.Context, name string) (bool, error) {
	guest, err := h.admitSpeaker(ctx, verbCreate, name)
	return guest, h.accessRefused(ctx, name, err)
}

func (h *hub) admitTranscriptRead(ctx context.Context, name string) error {
	_, err := h.authorize(ctx, []string{nsSession, "log", "--" + paramName, name})
	return err
}

func (h *hub) mayWatchEvents(principal authz.Principal) bool {
	return h.gate().MayRun(principal, []string{nsSession, sessioncmd.VerbWatch})
}

func (h *hub) refusedDispatch(ctx context.Context, args []string, err error) error {
	return h.accessRefused(ctx, h.gate().Target(args), err)
}

func (h *hub) accessRefused(ctx context.Context, session string, err error) error {
	return h.chat().Refused(ctx, session, err)
}

func (h *hub) chat() admission.Chat {
	return admission.Chat{
		Messages: h.messages,
		Language: func(session string) i18n.Language { return h.sessionLanguageSource(session)() },
		Refusals: roleRefusals(),
	}
}

func (h *hub) localized(err error) error {
	return LocalizeError(h.messages, h.textLanguage()(), err)
}
