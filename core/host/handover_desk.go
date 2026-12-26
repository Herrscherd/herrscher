package host

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/handover"
	"github.com/Herrscherd/herrscher/core/internal/session/handover/handovercmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type handoverAssembly struct {
	lang         languageSource
	reg          *cli.Registry
	store        *state.State
	sessions     *sessionTable
	ask          func(ctx context.Context, session, task string) (string, error)
	checkAccount func(ctx context.Context, input contracts.Input) error
}

func sessionHandoffCmd(name func(string) contracts.Name, assembly handoverAssembly) contracts.LeafNode {
	messages := assembly.sessions.messages
	return handovercmd.Leaf(name, handovercmd.Needs{
		Messages: messages,
		Desk: handover.New(handover.Needs{
			Sessions: handedSessions{store: assembly.store, lang: assembly.lang},
			Openings: handoverOpenings{messages: messages, reg: assembly.reg, store: assembly.store, checkAccount: assembly.checkAccount},
			Ask:      assembly.ask,
			Send:     assembly.sessions.sendFromSession,
			Now:      time.Now,
		}),
		Language: languageOfSessions(assembly.store, assembly.lang),
		Limit:    handoffLimit,
	})
}

func oneShotAsk(store *state.State, sessions *sessionTable, layout RuntimeLayout, instID string, seedCoord *coordinatorSlot, models *modelcatalog.Discovery, ledger usageLedger) func(ctx context.Context, session, task string) (string, error) {
	return func(ctx context.Context, session, task string) (string, error) {
		input := contracts.Input{Args: map[string]string{paramName: session, "task": task, "timeout": handoffBriefWait.String()}}
		outcome, err := runSeedVerb(ctx, sessions.messages, sessions.oneShotPersists, input, store, layout, instID, seedCoord.seedForwarder(layout), models, ledger)
		return outcome.text, err
	}
}

type handedSessions struct {
	store *state.State
	lang  languageSource
}

func (s handedSessions) Find(name string) (handover.Session, bool) {
	session, found := s.store.FindSession(name)
	if !found {
		return handover.Session{}, false
	}
	return handover.Session{
		Name:       session.Name,
		Vendor:     session.Vendor,
		Account:    session.Account,
		Connection: session.Connection,
		Language:   sessionLanguage(session, s.lang()),
	}, true
}

func (s handedSessions) Root(name string) string {
	return state.TreeRoot(s.store.SnapshotSessions(), name)
}

func (s handedSessions) UseConnection(name, connection string) error {
	return s.store.SetSessionConnection(name, connection)
}

type handoverOpenings struct {
	messages     *clitext.Messages
	reg          *cli.Registry
	store        *state.State
	checkAccount func(ctx context.Context, input contracts.Input) error
}

func (o handoverOpenings) CheckHost(host string) error {
	if host == "" {
		return nil
	}
	if _, found := o.store.FindHost(host); !found {
		return fleet.NotRegistered(o.store.SnapshotHosts(), host)
	}
	return nil
}

func (o handoverOpenings) CheckAccount(ctx context.Context, opening handover.Opening) error {
	return o.checkAccount(ctx, creationInput(opening))
}

func (o handoverOpenings) Open(ctx context.Context, opening handover.Opening) (string, error) {
	result, err := o.reg.Run(ctx, []string{nsSession, verbCreate}, creationInput(opening))
	return cli.Render(o.messages, result, err, false, i18n.English)
}

func (handoverOpenings) RefusesAccount(err error) bool {
	return errors.Is(err, accounts.ErrNotFound) || errors.Is(err, manager.ErrAccountVendor) ||
		errors.Is(err, manager.ErrAccountRemote) || errors.Is(err, errRemoteProfileAbsent)
}

func creationInput(opening handover.Opening) contracts.Input {
	args := map[string]string{paramName: opening.Name}
	for param, value := range map[string]string{
		"account":    opening.Account,
		paramProject: opening.Project,
		"model":      opening.Model,
		"vendor":     opening.Vendor,
		"host":       opening.Host,
		"under":      opening.Under,
		"channel-id": opening.Channel,
		"parent":     opening.Parent,
	} {
		if value != "" {
			args[param] = value
		}
	}
	return contracts.Input{Args: args}
}
