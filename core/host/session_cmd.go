package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/queuecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type sessionFinder interface {
	FindSession(name string) (state.Session, bool)
}

func namedSessionLanguage(st sessionFinder, name string, operator i18n.Language) i18n.Language {
	sess, ok := st.FindSession(name)
	if !ok {
		return i18n.Resolve(operator)
	}
	return sessionLanguage(sess, i18n.Resolve(operator))
}

func addSessionVerbs(reg *cli.Registry, messages *clitext.Messages, lang languageSource, store *state.State, layout RuntimeLayout, partDir, instID string, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access, seedCoord *coordinatorSlot, models *modelcatalog.Discovery, folds *transcripts.Cache, warnings io.Writer, log *slog.Logger) ([]contracts.Command, error) {
	seen := newSeenTable(time.Now())
	branches := worktree.NewWorktreer(messages, instID)
	var failures []error
	name := sessionLeafNames(&failures)
	lot := []contracts.Command{
		seedLeaf(name, sessions, store, layout, instID, seedCoord, models, localUsageLedger(partDir, store, sessions.messages, warnings, log)),
		sessionSendLeaf(name, sessions),
		sessionPickLeaf(name, messages, lang, access, approvals, sessions),
		sessionSeenLeaf(name, seen),
	}
	lot = append(lot, coordinationCommands(name, lang, store, sessions, warnings, seedCoord)...)
	if err := errors.Join(failures...); err != nil {
		return nil, err
	}
	queue, err := queuecmd.Family(queueNeeds(messages, lang, store, sessions))
	if err != nil {
		return nil, err
	}
	if err := reg.MountNative(queue); err != nil {
		return nil, err
	}
	if err := mountNoticeFamily(reg, noticeFamily{store: store, sessions: sessions}); err != nil {
		return nil, err
	}
	reads, err := sessionReadCommands(sessionReadSource{
		store: store, partDir: partDir, sessions: sessions, models: models, folds: folds, branches: branches,
		overview: overviewSource{st: store, branches: branches, partDir: partDir, sessions: sessions, approvals: approvals, folds: folds, seen: seen},
		messages: messages, lang: lang,
	})
	if err != nil {
		return nil, err
	}
	return append(lot, reads...), nil
}

func sessionLeafNames(failures *[]error) func(string) contracts.Name {
	return func(text string) contracts.Name { return cli.TreeName(text, failures) }
}

func sessionSeenLeaf(name func(string) contracts.Name, seen *seenTable) contracts.LeafNode {
	return contracts.Leaf(name(verbSeen), contracts.EffectWrite, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		seen.mark(input.Get(paramName), time.Now())
		return contracts.Result{}, nil
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func localUsageLedger(partDir string, store *state.State, messages *clitext.Messages, warnings io.Writer, log *slog.Logger) usageLedger {
	return usageLedger{partDir: partDir, current: store, messages: messages, warnings: warnings, log: log}
}

func seedLeaf(name func(string) contracts.Name, sessions *sessionTable, store *state.State, layout RuntimeLayout, instID string, seedCoord *coordinatorSlot, models *modelcatalog.Discovery, ledger usageLedger) contracts.LeafNode {
	return contracts.Leaf(name(verbSeed), contracts.EffectSend, func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
		cmdCtx, cancel := context.WithTimeout(cmdCtx, seedLimit)
		defer cancel()
		outcome, err := runSeedVerb(cmdCtx, sessions, input, store, layout, instID, seedCoord.seedForwarder(layout), models, ledger)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(outcome), nil
	}).Bound(seedLimit).Reconciled(false).Daemon(contracts.DaemonNone).Sessions(contracts.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("task", clitext.CmdParamSessionSeedTask, true).
		ValueParam("turn-id", clitext.CmdParamSessionSeedTurnID, false).
		ValueParam("timeout", clitext.CmdParamSessionSeedTimeout, false)
}

type seedOutcome struct {
	session string
	text    string
}

func (o seedOutcome) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{keySession: o.session, "reply": o.text})
}

func (o seedOutcome) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return o.text, nil
}

func runSeedVerb(ctx context.Context, sessions *sessionTable, input contracts.Input, store *state.State, layout RuntimeLayout, instID string, forward seedCommandForwarder, models *modelcatalog.Discovery, ledger usageLedger) (seedOutcome, error) {
	rawTurnID, supplied := input.Lookup("turn-id")
	turnID, err := resolveTurnID(rawTurnID, supplied)
	if err != nil {
		return seedOutcome{}, err
	}
	timeout, err := resolveSeedTimeout(input.Get("timeout"), os.Getenv, sessions.messages)
	if err != nil {
		return seedOutcome{}, err
	}
	runtime := oneShotSeedRuntimeFrom(ctx, sessions)
	runtime.timeout = timeout
	if runtime.localRun {
		runtime.models = models
		runtime.warnings = ledger.warnings
		runtime.recordUsage = ledger.oneShotRecorder(runtime)
	}
	reply, err := runOneShotSeedCommand(
		ctx, store, input.Get(paramName), input.Get("task"),
		turnID, runtime,
		layout, instID, forward,
	)
	if err != nil {
		return seedOutcome{}, err
	}
	return seedOutcome{session: input.Get(paramName), text: reply}, nil
}

func (t *sessionTable) runsGateway(kind string) bool {
	t.mu.Lock()
	gateways := t.gateways
	t.mu.Unlock()
	return slices.ContainsFunc(gateways, func(dep Deps) bool {
		return dep.Gateway != nil && dep.Gateway.Manifest().Kind == kind
	})
}

func cliScrollback(log *slog.Logger, partDir, name string, lang i18n.Language) []contracts.ScrollbackLine {
	lines := scrollbackOf(log, partDir, name)
	for idx := range lines {
		if lines[idx].Notice != nil && lines[idx].Text == "" {
			lines[idx].Text = clitext.RenderNotice(lang, *lines[idx].Notice)
		}
	}
	return lines
}

const (
	verbPick = "pick"
	verbSeen = "seen"
	verbSend = "send"
)
