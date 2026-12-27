package host

import (
	"errors"
	"io"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed/noticecmd"
	"github.com/Herrscherd/herrscher/core/internal/session/queuecmd"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

type sessionFinder interface {
	FindSession(name string) (state.Session, bool)
}

func namedSessionLanguage(st sessionFinder, name string, operator i18n.Language) i18n.Language {
	sess, ok := st.FindSession(name)
	if !ok {
		return i18n.Resolve(operator)
	}
	return sess.LanguageOr(i18n.Resolve(operator))
}

func addSessionVerbs(reg *cli.Registry, messages *clitext.Messages, lang languageSource, store *state.State, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access, seedCoord *coordinatorSlot, oneShots oneShotDesk, warnings io.Writer) ([]contracts.Command, error) {
	var failures []error
	name := sessionLeafNames(&failures)
	lot := []contracts.Command{
		sessioncmd.Seed(name, oneShots.needs()),
		sessionSendLeaf(name, sessions),
		sessionPickLeaf(name, messages, lang, access, approvals, sessions),
	}
	lot = append(lot, coordinationCommands(name, lang, store, sessions, warnings, seedCoord)...)
	if err := errors.Join(failures...); err != nil {
		return nil, err
	}
	queue, err := queuecmd.Family(queueNeeds(messages, lang, store, sessions))
	if err != nil {
		return nil, err
	}
	err = reg.MountNative(queue)
	if err != nil {
		return nil, err
	}
	announcements, err := noticecmd.Family(noticecmd.Needs{Feed: sessions.notices, People: accessview.Of(store)})
	if err != nil {
		return nil, err
	}
	err = reg.MountNative(announcements)
	if err != nil {
		return nil, err
	}
	return lot, nil
}

func namedSessionLeaves(declare func(name func(string) contracts.Name) []contracts.Command) ([]contracts.Command, error) {
	var failures []error
	commands := declare(sessionLeafNames(&failures))
	return commands, errors.Join(failures...)
}

func sessionLeafNames(failures *[]error) func(string) contracts.Name {
	return func(text string) contracts.Name { return cli.TreeName(text, failures) }
}

func localUsageLedger(partDir string, store *state.State, messages *clitext.Messages, warnings io.Writer, log *slog.Logger) usageLedger {
	return usageLedger{partDir: partDir, current: store, messages: messages, warnings: warnings, log: log}
}

func (t *sessionTable) runsGateway(kind string) bool {
	t.mu.Lock()
	gateways := t.gateways
	t.mu.Unlock()
	return slices.ContainsFunc(gateways, func(dep Deps) bool {
		return dep.Gateway != nil && dep.Gateway.Manifest().Kind == kind
	})
}

const (
	verbPick = "pick"
	verbSend = "send"
)
