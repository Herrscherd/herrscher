package host

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errNoPendingChoice = localized.NewSentinel(clitext.HostFaultNoPendingChoice, "has no pending choice")

func replyText(cliMessages *clitext.Messages, lang i18n.Language) *clitext.Translator {
	return cliMessages.For(i18n.Resolve(lang))
}

func namedSessionLanguage(st sessionFinder, name string, operator i18n.Language) i18n.Language {
	sess, ok := st.FindSession(name)
	if !ok {
		return i18n.Resolve(operator)
	}
	return sessionLanguage(sess, i18n.Resolve(operator))
}

func addSessionVerbs(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, store *state.State, layout RuntimeLayout, partDir, instID string, approvals *approvalTable, sessions *sessionTable, seedCoord *coordinatorSlot, models *ModelDiscovery, folds *transcripts.Cache, warnings io.Writer, log *slog.Logger) error {
	seen := newSeenTable(time.Now())
	branches := worktree.NewWorktreer(cliMessages, instID)
	{
		var verbs cli.Declared
		verbs.Add(seedVerb(sessions, store, layout, instID, seedCoord, localUsageLedger(partDir, store, sessions.messages, warnings, log)))
		addSessionCoordinationVerbs(&verbs, sessions.messages, cliMessages, store, lang, sessions.notices, warnings, seedCoord, &ctxMutex{})
		verbs.Add(sessionSendVerb(sessions))
		verbs.Add(sessionPickVerb(cliMessages, lang, store, approvals, sessions))
		verbs.Add(sessionInfoVerb(store, partDir, sessions, models, folds, branches))
		verbs.Add(sessionChangesVerb(cliMessages, lang, store))
		verbs.Add(sessionCommitsVerb(cliMessages, lang, store))
		verbs.Add(sessionGitVerb(cliMessages, lang, store))
		verbs.Add(sessionCommitVerb(cliMessages, lang, store))
		verbs.Add(sessionRevertVerb(cliMessages, lang, store))
		verbs.Add(sessionPushVerb(cliMessages, lang, store))
		verbs.Add(sessionOverviewVerb(overviewSource{st: store, branches: branches, partDir: partDir, sessions: sessions, approvals: approvals, folds: folds, seen: seen}))
		verbs.Add(sessionSeenVerb(seen))
		verbs.Add(sessionScrollbackVerb(store.Log(), partDir, lang))
		verbs.Add(sessionWatchVerb(sessions.messages, store, sessions.journal))
		verbs.Add(attachVerb(sessions.messages, store, sessions.journal))
		verbs.Add(sessionFollowVerb(store, sessions))
		verbs.Add(sessionUnfollowVerb(store, sessions))
		verbs.Add(sessionInterruptVerb(cliMessages, lang, sessions))
		verbs.Add(sessionCompactVerb(cliMessages, lang, store, sessions))
		verbs.Add(sessionContextVerb(store, sessions))
		verbs.Add(sessionSetCompactVerb(sessions.messages, store))
		verbs.Add(sessionSetAccountVerb(sessions.messages, cliMessages, lang, store))
		verbs.Add(sessionLangVerb(cliMessages, store, lang))
		verbs.Add(sessionTitleVerb(cliMessages, store, lang))
		verbs.Add(sessionAccountsVerb(sessions.messages, cliMessages, lang, store))
		if err := verbs.AddTo(reg); err != nil {
			return err
		}
	}
	return mountQueueFamily(reg, queueFamily{store: store, sessions: sessions, cliMessages: cliMessages, lang: lang})
}

func sessionSeenVerb(seen *seenTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, "seen").
		Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionSeen).
		Param(paramName, clitext.CmdParamSessionName, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			seen.mark(input.Get(paramName), time.Now())
			return contracts.Result{}, nil
		})
}

func addCheckpointCommands(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable, models *ModelDiscovery) error {
	{
		var verbs cli.Declared
		verbs.All(addCheckpointVerbs(cliMessages, lang, store, sessions, models))
		return verbs.AddTo(reg)
	}
}

func localUsageLedger(partDir string, store *state.State, messages *hostMessages, warnings io.Writer, log *slog.Logger) usageLedger {
	return usageLedger{partDir: partDir, current: store, messages: messages, warnings: warnings, log: log}
}

func seedVerb(sessions *sessionTable, store *state.State, layout RuntimeLayout, instID string, seedCoord *coordinatorSlot, ledger usageLedger) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbSeed).Bound(seedLimit).
		Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionSeed).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("task", clitext.CmdParamSessionSeedTask, true).
		ValueParam("turn-id", clitext.CmdParamSessionSeedTurnID, false).
		ValueParam("timeout", clitext.CmdParamSessionSeedTimeout, false).
		Do(func(cmdCtx context.Context, input contracts.Input) (contracts.Result, error) {
			cmdCtx, cancel := context.WithTimeout(cmdCtx, seedLimit)
			defer cancel()
			return cli.Data(runSeedVerb(cmdCtx, sessions.messages, sessions.cliMessages, sessions.oneShotPersists, input, store, layout, instID, seedCoord.coord, ledger))
		})
}

func runSeedVerb(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, newOneShot func() *persistWrites, input contracts.Input, store *state.State, layout RuntimeLayout, instID string, coord contracts.Coordinator, ledger usageLedger) (string, error) {
	rawTurnID, supplied := input.Lookup("turn-id")
	turnID, err := resolveTurnID(rawTurnID, supplied)
	if err != nil {
		return "", err
	}
	timeout, err := resolveSeedTimeout(input.Get("timeout"), os.Getenv, messages)
	if err != nil {
		return "", err
	}
	runtime := oneShotSeedRuntimeFrom(ctx, messages, cliMessages, newOneShot)
	runtime.timeout = timeout
	if runtime.localRun {
		runtime.warnings = ledger.warnings
		runtime.recordUsage = ledger.oneShotRecorder(runtime)
	}
	reply, err := runOneShotSeedCommand(
		ctx, store, input.Get(paramName), input.Get("task"),
		turnID, runtime,
		coord, layout, instID, forwarderFor(messages, layout),
	)
	if err != nil {
		return "", err
	}
	if input.JSON {
		b, err := json.Marshal(map[string]string{keySession: input.Get(paramName), "reply": reply})
		return string(b), err
	}
	return reply, nil
}

func sessionSendVerb(sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, "send").
		Help(clitext.CmdHelpSessionSend).
		Access(nsSession, contracts.LevelSend).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("text", clitext.CmdParamSessionSendText, true).
		Param("author", clitext.CmdParamSessionSendAuthor, false).
		Param("attachments", clitext.CmdParamSessionSendAttachments, false).
		Param("origin", clitext.CmdParamSessionSendOrigin, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, sendToSession(ctx, sessions, in)
		})
}

var errSessionOriginForged = localized.NewSentinel(clitext.HostFaultSessionOriginForged, "only the operator names the gateway a message comes from: a session or a device sends it without origin")

var errSessionOriginUnknown = localized.NewSentinel(clitext.HostFaultSessionOriginUnknown, "the origin of a message is terminal or the kind of a gateway this daemon runs")

func messageOrigin(ctx context.Context, sessions *sessionTable, requested string) (contracts.Conversation, error) {
	if requested == "" {
		return contracts.Conversation{}, nil
	}
	if principalOf(ctx).ID != authz.LocalPrincipal {
		return contracts.Conversation{}, errSessionOriginForged
	}
	if !sessions.knownOrigin(requested) {
		return contracts.Conversation{}, errSessionOriginUnknown
	}
	return contracts.Conversation{Gateway: requested}, nil
}

func (t *sessionTable) knownOrigin(name string) bool {
	if name == state.HomeTerminal {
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

func sendToSession(ctx context.Context, sessions *sessionTable, input contracts.Input) error {
	atts, err := parseAttachmentPaths(sessions.messages, input.Get("attachments"))
	if err != nil {
		return err
	}
	origin, err := messageOrigin(ctx, sessions, input.Get("origin"))
	if err != nil {
		return err
	}
	author := input.Get("author")
	if author == "" {
		author = "you"
	}
	if !sessions.Submit(ctx, input.Get(paramName), contracts.Inbound{
		Author:       author,
		AuthorID:     "local",
		Text:         input.Get("text"),
		Attachments:  atts,
		Conversation: origin,
	}) {
		return &NotFoundError{Kind: liveSessionKind, Name: input.Get(paramName)}
	}
	return nil
}

func sessionInfoVerb(store *state.State, partDir string, sessions *sessionTable, models *ModelDiscovery, folds *transcripts.Cache, branches worktree.BranchReader) (contracts.Cmd, error) {
	return contracts.New(nsSession, "info").Reads().
		Help(clitext.CmdHelpSessionInfo).
		Do(func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			budgeted, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
			defer cancel()
			b, err := json.Marshal(sessionInfos(budgeted, store, partDir, folds, branches, sessions.compaction, modelTermsFor(models)))
			return contracts.DataResult(string(b)), err
		})
}

func sessionOverviewVerb(src overviewSource) (contracts.Cmd, error) {
	return contracts.New(nsSession, "overview").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionOverview).
		Do(func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			budgeted, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
			defer cancel()
			b, err := json.Marshal(src.overviews(budgeted))
			return contracts.DataResult(string(b)), err
		})
}

func sessionScrollbackVerb(log *slog.Logger, partDir string, lang languageSource) (contracts.Cmd, error) {
	return contracts.New(nsSession, "scrollback").Reads().
		Help(clitext.CmdHelpSessionScrollback).
		Param(paramName, clitext.CmdParamSessionName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			b, err := json.Marshal(cliScrollback(log, partDir, in.Get(paramName), clitext.CallerLanguage(ctx, lang)))
			return contracts.DataResult(string(b)), err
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

func sessionPickVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State, approvals *approvalTable, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbPick).
		Access(nsSession, contracts.LevelAdmin).
		Help(clitext.CmdHelpSessionPick).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam("value", clitext.CmdParamSessionPickValue, true).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			name, value := input.Get(paramName), input.Get("value")
			if strings.HasPrefix(value, accessPickPrefix) {
				if err := answerAccessPick(ctx, store, sessions, value); err != nil {
					return contracts.Result{}, err
				}
				return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.SessionPicked, clitext.Params{clitext.ParamName: name})), nil
			}
			if approvalPickMalformed(value) {
				return contracts.Result{}, nameRefusal(sessions.messages, errApprovalPickMalformed, msgApprovalPickMalformed, contracts.CodeApprovalPickMalformed, name)
			}
			if approvalPickNotOwned(approvals, name, value) {
				return contracts.Result{}, nameRefusal(sessions.messages, errApprovalNotOwned, msgApprovalPickNotOwned, contracts.CodeApprovalPickNotOwned, name)
			}
			handled, err := answerApprovalPick(approvals, name, value)
			if err != nil {
				return contracts.Result{}, err
			}
			if handled || sessions.pick(name, value) {
				return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.SessionPicked, clitext.Params{clitext.ParamName: name})), nil
			}
			return contracts.Result{}, &choiceRefusedError{Name: name}
		})
}

func sessionInterruptVerb(cliMessages *clitext.Messages, lang languageSource, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, "interrupt").
		Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionInterrupt).
		Param(paramName, clitext.CmdParamSessionName, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			if !sessions.Interrupt(input.Get(paramName)) {
				return contracts.Result{}, &noTurnInFlightError{Session: input.Get(paramName)}
			}
			return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.SessionInterrupted, clitext.Params{clitext.ParamName: input.Get(paramName)})), nil
		})
}

const verbCompact = "compact"

func sessionCompactVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, verbCompact).Bound(historyCallTimeout+compactionCallTimeout).
		Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionCompact).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("instruction", clitext.CmdParamSessionCompactInstruction, false).
		Param("origin", clitext.CmdParamSessionSendOrigin, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(compactSession(ctx, cliMessages, lang(), store, sessions, in))
		})
}

func compactSession(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, sessions *sessionTable, input contracts.Input) (string, error) {
	name := input.Get(paramName)
	if _, ok := store.FindSession(name); !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := sessions.lookup(name)
	if driver == nil {
		return "", &NotFoundError{Kind: liveSessionKind, Name: name}
	}
	if !driver.compactSupported() {
		return "", unsupportedCompaction(name, driver.modelNow().vendor)
	}
	origin, err := messageOrigin(ctx, sessions, input.Get("origin"))
	if err != nil {
		return "", err
	}
	merged, accepted := driver.requestCompaction(input.Get("instruction"), origin)
	if !accepted {
		return "", queueFullCompaction(name)
	}
	if merged {
		return mergedCompactNotice(cliMessages, lang, name, input.Get("instruction")), nil
	}
	return "", nil
}

func sessionContextVerb(store *state.State, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New(nsSession, "context").Reads().
		Help(clitext.CmdHelpSessionContext).
		Param(paramName, clitext.CmdParamSessionName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(sizeSessionContext(ctx, store, sessions, in.Get(paramName)))
		})
}

func sizeSessionContext(ctx context.Context, store *state.State, sessions *sessionTable, name string) (string, error) {
	if _, ok := store.FindSession(name); !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := sessions.lookup(name)
	if driver == nil {
		return "", &NotFoundError{Kind: liveSessionKind, Name: name}
	}
	sizes, err := driver.sizeContext(ctx)
	if err != nil {
		return "", err
	}
	return encodeContextSizes(sizes)
}

func mergedCompactNotice(cliMessages *clitext.Messages, lang i18n.Language, name, instruction string) string {
	var key clitext.Key = clitext.SessionCompactMergedKept
	if instruction != "" {
		key = clitext.SessionCompactMergedReplaced
	}
	return replyText(cliMessages, lang).Text(key, clitext.Params{clitext.ParamName: name})
}

func sessionSetCompactVerb(messages *hostMessages, store *state.State) (contracts.Cmd, error) {
	return contracts.New(nsSession, "set-compact").
		Access(nsSession, contracts.LevelAdmin).
		Help(clitext.CmdHelpSessionSetCompact).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param("percent", clitext.CmdParamSessionSetCompactPercent, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			name := input.Get(paramName)
			ok, err := applyCompactPercent(messages, store, name, input.Get("percent"))
			if err != nil {
				return contracts.Result{}, err
			}
			if !ok {
				return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
			}
			return contracts.Result{}, nil
		})
}

func applyCompactPercent(messages *hostMessages, store *state.State, name, raw string) (bool, error) {
	if raw == "" {
		return store.SetCompactPercent(name, nil)
	}
	percent, err := strconv.Atoi(raw)
	if err != nil {
		return false, wrapHost(messages, err, msgSessionPercent, map[string]any{"Raw": raw})
	}
	if err := contracts.ValidateAutoCompactPercent(percent); err != nil {
		return false, err
	}
	return store.SetCompactPercent(name, &percent)
}

func sessionLangVerb(cliMessages *clitext.Messages, store *state.State, operator languageSource) (contracts.Cmd, error) {
	return contracts.New(nsSession, "lang").
		Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionLang).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramLang, clitext.CmdParamSessionLangLang, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(setSessionLang(cliMessages, store, operator(), input.Get(paramName), input.Get(paramLang)))
		})
}

func setSessionLang(cliMessages *clitext.Messages, store *state.State, operator i18n.Language, name, raw string) (string, error) {
	choice, reset, err := parseSessionLangChoice(strings.TrimSpace(raw))
	if err != nil {
		return "", &cliKeyError{messages: cliMessages, key: clitext.HostErrUnsupportedLang, params: clitext.Params{clitext.ParamLang: raw, clitext.ParamChoices: clitext.Choices(language.Settings())}, cause: err}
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
		return replyText(cliMessages, operator).Text(clitext.HostSessionLangReset, clitext.Params{clitext.ParamName: name, clitext.ParamLang: i18n.Resolve(operator).String()}), nil
	}
	return replyText(cliMessages, choice).Text(clitext.HostSessionLangSet, clitext.Params{clitext.ParamName: name, clitext.ParamLang: choice.String()}), nil
}

func parseSessionLangChoice(raw string) (i18n.Language, bool, error) {
	if raw == "" || raw == language.Auto {
		return 0, true, nil
	}
	lang, err := language.FromLocale(raw)
	return lang, false, err
}
