package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

var errNoPendingChoice = localized.NewSentinel(clitext.HostFaultNoPendingChoice, "has no pending choice")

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
		sessionFollowLeaf(name, store, sessions, lang),
		sessionUnfollowLeaf(name, store, sessions, lang),
	}
	lot = append(lot, coordinationCommands(name, lang, store, sessions, warnings, seedCoord)...)
	if err := errors.Join(failures...); err != nil {
		return nil, err
	}
	if err := mountQueueFamily(reg, queueFamily{store: store, sessions: sessions, messages: messages, lang: lang}); err != nil {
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

func sessionSendLeaf(name func(string) contracts.Name, sessions *sessionTable) contracts.LeafNode {
	return sessionSendLeafRunning(name, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, sendToSession(ctx, sessions, in)
	})
}

func sessionSendLeafRunning(name func(string) contracts.Name, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return contracts.Leaf(name(verbSend), contracts.EffectSend, run).Bound(seedMaxTurnTimeout).Sessions(contracts.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("text", clitext.CmdParamSessionSendText, true).
		Param("author", clitext.CmdParamSessionSendAuthor, false).
		Param("attachments", clitext.CmdParamSessionSendAttachments, false).
		Param("origin", clitext.CmdParamSessionSendOrigin, false)
}

var errSessionOriginForged = localized.NewSentinel(clitext.HostFaultSessionOriginForged, "only the operator names the gateway a message comes from: a session or a device sends it without origin")

var errSessionOriginUnknown = localized.NewSentinel(clitext.HostFaultSessionOriginUnknown, "the origin of a message is terminal or the kind of a gateway this daemon runs")

func messageOrigin(ctx context.Context, sessions *sessionTable, requested string) (contracts.Conversation, error) {
	if requested == "" {
		return contracts.Conversation{}, nil
	}
	if authz.PrincipalFrom(ctx).ID != authz.LocalPrincipal {
		return contracts.Conversation{}, errSessionOriginForged
	}
	if !sessions.knownOrigin(requested) {
		return contracts.Conversation{}, errSessionOriginUnknown
	}
	return contracts.Conversation{Gateway: requested}, nil
}

func (t *sessionTable) knownOrigin(name string) bool {
	if name == home.Terminal {
		return true
	}
	t.mu.Lock()
	gateways := t.gateways
	t.mu.Unlock()
	for _, dep := range gateways {
		if dep.Gateway != nil && dep.Gateway.Manifest().Kind == name {
			return true
		}
	}
	return false
}

func parseAttachmentPaths(messages *clitext.Messages, raw string) ([]contracts.Attachment, error) {
	if raw == "" {
		return nil, nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(raw), &paths); err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.DaemonAttachments, nil)
	}
	out := make([]contracts.Attachment, 0, len(paths))
	for _, path := range paths {
		out = append(out, contracts.Attachment{
			Filename: filepath.Base(path),
			URL:      (&url.URL{Scheme: "file", Path: path}).String(),
		})
	}
	return out, nil
}

func (t *sessionTable) sendFromSession(ctx context.Context, target, from, text string) error {
	return t.SubmitFrom(ctx, target, contracts.Inbound{
		Author:   "session " + from,
		AuthorID: authz.LocalPersonID,
		Text:     text,
	}, exchange.Exchange{From: from, Genre: exchange.Message})
}

func sendToSession(ctx context.Context, sessions *sessionTable, input contracts.Input) error {
	atts, err := parseAttachmentPaths(sessions.messages, input.Get("attachments"))
	if err != nil {
		return err
	}
	origin, err := messageOrigin(ctx, sessions, input.Get("origin"))
	if err != nil {
		return err
	}
	from := authz.PrincipalFrom(ctx).Session
	author := input.Get("author")
	sent := exchange.Exchange{}
	switch {
	case from != "":
		author = from
		sent = exchange.Exchange{From: from, Genre: exchange.Message}
	case author == "":
		author = "you"
	}
	return sessions.SubmitFrom(ctx, input.Get(paramName), contracts.Inbound{
		Author:       author,
		AuthorID:     authz.LocalPersonID,
		Text:         input.Get("text"),
		Attachments:  atts,
		Conversation: origin,
	}, sent)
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

func sessionPickLeaf(names func(string) contracts.Name, messages *clitext.Messages, lang languageSource, access *connection.Access, approvals *approvaldesk.Desk, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(names(verbPick), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		name, value := input.Get(paramName), input.Get("value")
		if strings.HasPrefix(value, accessPickPrefix) {
			if err := answerAccessPick(ctx, access, value); err != nil {
				return contracts.Result{}, err
			}
			return contracts.DataResult(messages.For(lang()).Text(clitext.SessionPicked, clitext.Params{clitext.ParamName: name})), nil
		}
		handled, err := approvalview.AnswerPick(sessions.messages, approvals, name, value, approvalview.RemoteOrigin(ctx))
		if err != nil {
			return contracts.Result{}, err
		}
		if handled || sessions.Pick(name, value) {
			return contracts.DataResult(messages.For(lang()).Text(clitext.SessionPicked, clitext.Params{clitext.ParamName: name})), nil
		}
		return contracts.Result{}, &choiceRefusedError{Name: name}
	}).Answers(true).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam("value", clitext.CmdParamSessionPickValue, true)
}

func sessionInterruptVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name("interrupt"), contracts.EffectWrite, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		if !sessions.Interrupt(input.Get(paramName)) {
			return contracts.Result{}, &noTurnInFlightError{Session: input.Get(paramName)}
		}
		return contracts.DataResult(messages.For(lang()).Text(clitext.SessionInterrupted, clitext.Params{clitext.ParamName: input.Get(paramName)})), nil
	}).Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).Access(authz.SessionResource).Lifecycle(true).Unnamed(true).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

const (
	verbPick = "pick"
	verbSeen = "seen"
	verbSend = "send"
)

const verbCompact = "compact"

func sessionCompactVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name(verbCompact), contracts.EffectWrite, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		return cli.Data(compactSession(ctx, messages, lang(), store, sessions, in))
	}).Bound(bridgecall.HistoryWait+bridgecall.CompactionWait).Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).Access(authz.SessionResource).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).Param("instruction", clitext.CmdParamSessionCompactInstruction, false).Param("origin", clitext.CmdParamSessionSendOrigin, false)
}

func compactSession(ctx context.Context, messages *clitext.Messages, lang i18n.Language, store *state.State, sessions *sessionTable, input contracts.Input) (string, error) {
	name := input.Get(paramName)
	if _, ok := store.FindSession(name); !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := sessions.Lookup(name)
	if driver == nil {
		return "", &NotFoundError{Kind: liveSessionKind, Name: name}
	}
	if err := driver.Compaction.Supported(); err != nil {
		return "", err
	}
	origin, err := messageOrigin(ctx, sessions, input.Get("origin"))
	if err != nil {
		return "", err
	}
	merged, err := driver.Compaction.Request(input.Get("instruction"), func() bool {
		return driver.Backlog.Send(backlog.Item{Event: contracts.Event{T: eventwire.EventCompactNow}, Origin: origin}) == nil
	})
	if err != nil {
		return "", err
	}
	if merged {
		return mergedCompactNotice(messages, lang, name, input.Get("instruction")), nil
	}
	return "", nil
}

func sizeSessionContext(ctx context.Context, store *state.State, sessions *sessionTable, name string) (string, error) {
	if _, ok := store.FindSession(name); !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := sessions.Lookup(name)
	if driver == nil {
		return "", &NotFoundError{Kind: liveSessionKind, Name: name}
	}
	sizes, err := driver.Bridge.Sizes(ctx)
	if err != nil {
		return "", err
	}
	return encodeContextSizes(sizes)
}

func encodeContextSizes(sizes []contracts.InjectedPart) (string, error) {
	raw, err := json.Marshal(sizes)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func mergedCompactNotice(messages *clitext.Messages, lang i18n.Language, name, instruction string) string {
	var key clitext.Key = clitext.SessionCompactMergedKept
	if instruction != "" {
		key = clitext.SessionCompactMergedReplaced
	}
	return messages.For(lang).Text(key, clitext.Params{clitext.ParamName: name})
}

func sessionSetCompactLeaf(name func(string) contracts.Name, messages *clitext.Messages, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("set-compact"), contracts.EffectAdmin, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		target := input.Get(paramName)
		ok, err := applyCompactPercent(messages, store, target, input.Get("percent"))
		if err != nil {
			return contracts.Result{}, err
		}
		if !ok {
			return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: target}
		}
		return contracts.Result{}, nil
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("percent", clitext.CmdParamSessionSetCompactPercent, false)
}

func applyCompactPercent(messages *clitext.Messages, store *state.State, name, raw string) (bool, error) {
	if raw == "" {
		return store.SetCompactPercent(name, nil)
	}
	percent, err := strconv.Atoi(raw)
	if err != nil {
		return false, messages.CausedFailure(i18n.English, err, clitext.SessionPercent, map[string]any{"Raw": raw})
	}
	if err := contracts.ValidateAutoCompactPercent(percent); err != nil {
		return false, err
	}
	return store.SetCompactPercent(name, &percent)
}

func sessionLangLeaf(name func(string) contracts.Name, messages *clitext.Messages, store *state.State, operator languageSource) contracts.LeafNode {
	return contracts.Leaf(name("lang"), contracts.EffectWrite, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(setSessionLang(messages, store, operator(), input.Get(paramName), input.Get(paramLang)))
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramLang, clitext.CmdParamSessionLangLang, true)
}

func setSessionLang(messages *clitext.Messages, store *state.State, operator i18n.Language, name, raw string) (string, error) {
	choice, reset, err := parseSessionLangChoice(strings.TrimSpace(raw))
	if err != nil {
		return "", messages.Failure(i18n.English, err, clitext.HostErrUnsupportedLang, clitext.Params{clitext.ParamLang: raw, clitext.ParamChoices: clitext.Choices(language.Settings())})
	}
	stored := ""
	if !reset {
		stored = choice.String()
	}
	found, err := store.SetSessionLanguage(name, stored)
	if err != nil {
		return "", err
	}
	if !found {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	if reset {
		return messages.For(operator).Text(clitext.HostSessionLangReset, clitext.Params{clitext.ParamName: name, clitext.ParamLang: i18n.Resolve(operator).String()}), nil
	}
	return messages.For(choice).Text(clitext.HostSessionLangSet, clitext.Params{clitext.ParamName: name, clitext.ParamLang: choice.String()}), nil
}

func parseSessionLangChoice(raw string) (i18n.Language, bool, error) {
	if raw == "" || raw == language.Auto {
		return 0, true, nil
	}
	lang, err := language.FromLocale(raw)
	return lang, false, err
}
