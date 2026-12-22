package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbHandoff         = "handoff"
	paramUnder          = "under"
	paramChannel        = "channel-id"
	paramParent         = "parent"
	handoffBriefWait    = 10 * time.Minute
	shellSafeChars      = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._/:=+-"
	handoffAgentPerHour = 3
	handoffWindow       = time.Hour
	handoffBriefTask    = "Write the handover brief of this conversation, for a session that does not have your history: " +
		"what is built, what is decided, what stays open (the questions the operator has not settled), " +
		"the files, branches and PRs in play, and the immediate next step. " +
		"Reply only with the brief, without preamble, and change nothing in the repository."
)

var (
	errHandoffTargets      = localized.NewSentinel(clitext.HostFaultHandoffTargets, "--under and --channel-id are exclusive: a category holds a new conversation, a channel adopts an existing one")
	errHandoffAgentTargets = localized.NewSentinel(clitext.HostFaultHandoffAgentTargets, "an agent hands off only under its own session: --under and --channel-id are the operator's to choose")
	errHandoffAgentHost    = localized.NewSentinel(clitext.HostFaultHandoffAgentHost, "an agent hands off on its own machine: choosing another machine is the operator's call, or the agent moves its own session with session move, which asks the operator")
	errHandoffNoCreate     = localized.NewSentinel(clitext.HostFaultHandoffNoCreate, "session create is not registered, so session handoff has nothing to create the new session with")
	errHandoffNoSource     = localized.NewSentinel(clitext.HostFaultHandoffNoSource, "name the session to hand off with --name")
	errHandoffBusy         = localized.NewSentinel(clitext.HostFaultHandoffBusy, "a handoff from this session is already running: wait for it to finish")
	errHandoffQuota        = localized.NewSentinel(clitext.HostFaultHandoffQuota, "this session has reached its handoff limit for the last hour: the operator can still run the handoff")
)

type handoffDeps struct {
	messages       *hostMessages
	cliMessages    *clitext.Messages
	lang           languageSource
	sessionLang    func(name string) i18n.Language
	exists         func(name string) bool
	checkHost      func(host string) error
	root           func(name string) string
	account        func(name string) string
	brief          handoffBrief
	create         func(ctx context.Context, in contracts.Input) (string, error)
	send           func(ctx context.Context, target, author, text string) error
	keepConnection func(source, target string) error
	limit          *handoffLimiter
	checkAccount   func(input contracts.Input) error
}

type handoffLimiter struct {
	mu       sync.Mutex
	now      func() time.Time
	inFlight map[string]bool
	granted  map[string][]time.Time
}

func newHandoffLimiter(now func() time.Time) *handoffLimiter {
	return &handoffLimiter{now: now, inFlight: make(map[string]bool), granted: make(map[string][]time.Time)}
}

func (l *handoffLimiter) acquire(tree string) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inFlight[tree] {
		return nil, errHandoffBusy
	}
	now := l.now()
	l.forgetIdle(now)
	if len(l.granted[tree]) >= handoffAgentPerHour {
		return nil, errHandoffQuota
	}
	l.granted[tree] = append(l.granted[tree], now)
	l.inFlight[tree] = true
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.inFlight, tree)
	}, nil
}

func (l *handoffLimiter) forgetIdle(now time.Time) {
	for tree := range l.granted {
		recent := slices.DeleteFunc(slices.Clone(l.granted[tree]), func(at time.Time) bool {
			return now.Sub(at) >= handoffWindow
		})
		if len(recent) == 0 {
			delete(l.granted, tree)
			continue
		}
		l.granted[tree] = recent
	}
}

type handoffBrief func(ctx context.Context, source string) (string, error)

func sessionBrief(store *state.State, sessions *sessionTable, lang languageSource, layout RuntimeLayout, instID string, seedCoord *coordinatorSlot, models *ModelDiscovery, ledger usageLedger) handoffBrief {
	return func(ctx context.Context, source string) (string, error) {
		in := contracts.Input{Args: map[string]string{paramName: source, "task": handoffBriefTaskFor(store, source, lang()), "timeout": handoffBriefWait.String()}}
		return runSeedVerb(ctx, sessions.messages, sessions.cliMessages, sessions.oneShotPersists, in, store, layout, instID, seedCoord.coord, models, ledger)
	}
}

func sessionHandoffCmd(name func(string) contracts.Name, cliMessages *clitext.Messages, lang languageSource, managerCmds []contracts.Cmd, store *state.State, sessions *sessionTable, brief handoffBrief, checkAccount func(contracts.Input) error) (contracts.LeafNode, error) {
	create, ok := findCommand(managerCmds, nsSession, "create")
	if !ok {
		return contracts.LeafNode{}, errHandoffNoCreate
	}
	return sessionHandoffLeaf(name, handoffDeps{
		messages:    sessions.messages,
		cliMessages: cliMessages,
		lang:        lang,
		sessionLang: func(name string) i18n.Language {
			return namedSessionLanguage(store, name, lang())
		},
		exists: func(name string) bool {
			_, ok := store.FindSession(name)
			return ok
		},
		checkHost: knownHost(store),
		root: func(name string) string {
			return state.TreeRoot(store.SnapshotSessions(), name)
		},
		account: func(name string) string {
			session, _ := store.FindSession(name)
			return session.Account
		},
		brief: brief,
		create: func(ctx context.Context, in contracts.Input) (string, error) {
			res, err := create.Run(ctx, in)
			return cli.Render(sessions.cliMessages, res, err, i18n.English)
		},
		send: func(ctx context.Context, target, author, text string) error {
			return sendToSession(ctx, sessions, contracts.Input{Args: map[string]string{paramName: target, "author": author, "text": text}})
		},
		keepConnection: keepSourceConnection(store),
		limit:          newHandoffLimiter(time.Now),
		checkAccount:   checkAccount,
	}), nil
}

func keepSourceConnection(store *state.State) func(source, target string) error {
	return func(source, target string) error {
		fromSession, _ := store.FindSession(source)
		targetSession, found := store.FindSession(target)
		if !found {
			return &NotFoundError{Kind: kindSession, Name: target}
		}
		connID := inheritedConnection(fromSession, targetSession)
		if connID == "" {
			return nil
		}
		return store.SetSessionConnection(target, connID)
	}
}

func knownHost(store *state.State) func(host string) error {
	return func(host string) error {
		if host == "" {
			return nil
		}
		if _, ok := store.FindHost(host); !ok {
			return unknownHost(store, host, "")
		}
		return nil
	}
}

func findCommand(cmds []contracts.Cmd, path ...string) (contracts.Cmd, bool) {
	for index := range cmds {
		if slices.Equal(cmds[index].Path, path) {
			return cmds[index], true
		}
	}
	return contracts.Cmd{}, false
}

func sessionHandoffLeaf(name func(string) contracts.Name, deps handoffDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbHandoff), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, handoffLimit)
		defer cancel()
		return cli.Data(deps.run(ctx, input))
	}).Bound(handoffLimit).Sessions(contracts.SessionAll).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionHandoffName, false).
		Param(paramTo, clitext.CmdParamSessionHandoffTo, false).
		Param("project", clitext.CmdParamSessionHandoffProject, false).
		Param("model", clitext.CmdParamSessionHandoffModel, false).
		Param("vendor", clitext.CmdParamSessionHandoffVendor, false).
		Param(paramMoveHost, clitext.CmdParamSessionHandoffHost, false).
		Param("account", clitext.CmdParamSessionHandoffAccount, false).
		Param(paramUnder, clitext.CmdParamSessionHandoffUnder, false).
		Param(paramChannel, clitext.CmdParamSessionHandoffChannelID, false)
}

func (d handoffDeps) run(ctx context.Context, input contracts.Input) (string, error) {
	caller := principalOf(ctx)
	byAgent := caller.Session != ""
	source := strings.TrimSpace(input.Get(paramName))
	if source == "" {
		source = caller.Session
	}
	target := strings.TrimSpace(input.Get(paramTo))
	if target == "" {
		return handoffPointer(d.cliMessages, d.replyLang(source), source), nil
	}
	if err := checkHandoffTargets(input, byAgent); err != nil {
		return "", err
	}
	if err := d.checkHost(input.Get(paramMoveHost)); err != nil {
		return "", err
	}
	if source == "" {
		return "", errHandoffNoSource
	}
	if !d.exists(source) {
		return "", &NotFoundError{Kind: kindSession, Name: source}
	}
	if byAgent {
		return d.handOffAsAgent(ctx, caller.Session, source, target, input)
	}
	args, account, err := d.checkedArgs(source, target, "", input)
	if err != nil {
		return "", err
	}
	reply, brief, err := d.launch(ctx, source, input, account, args)
	if err != nil {
		return "", err
	}
	return d.deliver(ctx, source, target, reply, brief, account)
}

func checkHandoffTargets(input contracts.Input, byAgent bool) error {
	under, channel := input.Get(paramUnder), input.Get(paramChannel)
	if under != "" && channel != "" {
		return errHandoffTargets
	}
	if byAgent && (under != "" || channel != "") {
		return errHandoffAgentTargets
	}
	if byAgent && input.Get(paramMoveHost) != "" {
		return errHandoffAgentHost
	}
	return nil
}

func (d handoffDeps) handOffAsAgent(ctx context.Context, caller, source, target string, input contracts.Input) (string, error) {
	args, account, err := d.checkedArgs(source, target, source, input)
	if err != nil {
		return "", err
	}
	release, err := d.limit.acquire(d.root(caller))
	if err != nil {
		return "", err
	}
	defer release()
	reply, brief, err := d.launch(ctx, source, input, account, args)
	if err != nil {
		return "", err
	}
	return d.deliver(ctx, source, target, reply, brief, account)
}

func (d handoffDeps) checkedArgs(source, target, parent string, input contracts.Input) (map[string]string, string, error) {
	account := handoffAccount(input, d.account(source))
	args := newSessionArgs(target, account, input, parent)
	if err := d.checkAccount(contracts.Input{Args: args}); err != nil {
		return nil, "", inheritedAccountError(d.messages, input, source, account, err)
	}
	return args, account, nil
}

func (d handoffDeps) launch(ctx context.Context, source string, input contracts.Input, account string, args map[string]string) (string, string, error) {
	brief, err := d.brief(ctx, source)
	if err != nil {
		return "", "", wrapHost(d.messages, err, msgHandoffBriefFrom, map[string]any{sourceParam: source})
	}
	reply, err := d.create(ctx, contracts.Input{Args: args})
	if err != nil {
		return "", "", inheritedAccountError(d.messages, input, source, account, err)
	}
	if d.keepConnection != nil {
		if err := d.keepConnection(source, args[paramName]); err != nil {
			return "", "", err
		}
	}
	return reply, brief, nil
}

func inheritedConnection(from, to state.Session) string {
	if from.Connection == "" || from.Vendor != to.Vendor {
		return ""
	}
	return from.Connection
}

func handoffAccount(input contracts.Input, inherited string) string {
	if explicit, given := input.Lookup("account"); given {
		return explicit
	}
	return inherited
}

func isAccountRefusal(err error) bool {
	return errors.Is(err, accounts.ErrNotFound) || errors.Is(err, manager.ErrAccountVendor) ||
		errors.Is(err, manager.ErrAccountHost) || errors.Is(err, manager.ErrAccountRemote)
}

func inheritedAccountError(messages *hostMessages, input contracts.Input, source, account string, err error) error {
	if _, given := input.Lookup("account"); given || account == "" || !isAccountRefusal(err) {
		return err
	}
	return wrapHost(messages, err, msgHandoffAccountInherited, map[string]any{"Account": account, sourceParam: source, commandParam: retryCommand(source, input)})
}

func retryCommand(source string, input contracts.Input) string {
	parts := []string{"herrscher", paramSession, verbHandoff, retryFlag(paramName, source)}
	for _, key := range []string{paramTo, paramProject, "model", "vendor", paramMoveHost, paramUnder, paramChannel} {
		if value := input.Get(key); value != "" {
			parts = append(parts, retryFlag(key, value))
		}
	}
	return strings.Join(append(parts, "--account", `""`), " ")
}

func retryFlag(key, value string) string {
	tokens := cli.FlagArg(key, value)
	quoted := make([]string, 0, len(tokens))
	for _, token := range tokens {
		quoted = append(quoted, shellQuote(token))
	}
	return strings.Join(quoted, " ")
}

func shellQuote(value string) string {
	if strings.Trim(value, shellSafeChars) == "" {
		return value
	}
	return shellquote.Quote(value)
}

func (d handoffDeps) deliver(ctx context.Context, source, target, reply, brief, account string) (string, error) {
	if err := d.send(ctx, target, "session "+source, handoffMessage(source, brief)); err != nil {
		return "", wrapHost(d.messages, err, msgHandoffNotDelivered, map[string]any{nameParam: target})
	}
	return handoffReport(d.cliMessages, d.replyLang(source), source, target, reply, brief, account), nil
}

func newSessionArgs(target, account string, input contracts.Input, parent string) map[string]string {
	args := map[string]string{paramName: target}
	if account != "" {
		args["account"] = account
	}
	for _, key := range []string{"project", "model", "vendor", paramMoveHost, paramUnder, paramChannel} {
		if value := input.Get(key); value != "" {
			args[key] = value
		}
	}
	if parent != "" {
		args[paramParent] = parent
	}
	return args
}

func (d handoffDeps) replyLang(source string) i18n.Language {
	if d.sessionLang == nil {
		return i18n.Resolve(d.lang())
	}
	return d.sessionLang(source)
}

func handoffPointer(cliMessages *clitext.Messages, lang i18n.Language, source string) string {
	text := replyText(cliMessages, lang)
	where := text.Text(clitext.HostHandoffSession, nil)
	if source != "" {
		where = text.Text(clitext.ServeSessionFailed, clitext.Params{clitext.ParamName: source})
	}
	return text.Text(clitext.HostHandoffPointer, clitext.Params{clitext.ParamWhere: where, clitext.ParamTo: paramTo})
}

func handoffMessage(source, brief string) string {
	return "[Handover from session " + source + "]\n\n" + brief
}

func handoffReport(cliMessages *clitext.Messages, lang i18n.Language, source, target, reply, brief, account string) string {
	text := replyText(cliMessages, lang)
	if account == "" {
		account = text.Text(clitext.SessionAccountVendorDefault, nil)
	}
	return text.Text(clitext.HostHandoffReport, clitext.Params{
		clitext.ParamTarget:  target,
		clitext.ParamSource:  source,
		clitext.ParamAccount: account,
		clitext.ParamReply:   strings.TrimSpace(reply),
		clitext.ParamBrief:   strings.TrimSpace(brief),
	})
}

func handoffBriefTaskFor(store *state.State, source string, operator i18n.Language) string {
	session, _ := store.FindSession(source)
	directive := briefLanguageDirective(sessionLanguage(session, operator))
	if directive == "" {
		return handoffBriefTask
	}
	return handoffBriefTask + " " + directive
}

func briefLanguageDirective(lang i18n.Language) string {
	switch lang {
	case i18n.French:
		return "Write the brief in French."
	case i18n.English:
		return "Write the brief in English."
	}
	return ""
}
