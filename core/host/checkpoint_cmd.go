package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/cli"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbCheckpoints   = "checkpoints"
	verbRewind        = "rewind"
	verbUndo          = "undo"
	verbFork          = "fork"
	paramTo           = "to"
	paramWhat         = "what"
	paramForkAs       = "as"
	whatCode          = "code"
	whatConversation  = "conversation"
	whatBoth          = "both"
	noConversation    = "none"
	forkSuffix        = "-fork"
	checkpointTimeFmt = "15:04"
)

var (
	errConversationRestore = localized.NewSentinel(clitext.HostFaultConversationRestore, "conversation restore is not available at this checkpoint: "+
		"its backend keeps no message position to return to; nothing was changed")
	errConversationFork = localized.NewSentinel(clitext.HostFaultConversationFork, "fork refused: the conversation cannot be taken to this checkpoint "+
		"(its backend keeps no message position); nothing was created")
	errWhatInvalid       = localized.NewSentinel(clitext.HostFaultWhatUnknown, "--what takes an unknown value")
	errRewindNeedsDaemon = localized.NewSentinel(clitext.HostFaultRewindNeedsDaemon, "session rewind is only available from the running daemon")
	errForkNeedsDaemon   = localized.NewSentinel(clitext.HostFaultForkNeedsDaemon, "session fork is only available from the running daemon")
	errCheckpointNumber  = localized.NewSentinel(clitext.HostFaultCheckpointNumber, "checkpoint number must be a positive integer")
	errNotCheckpointable = localized.NewSentinel(clitext.HostFaultNotCheckpointable, "has no checkpoints: it runs in no worktree of its own, is a scratch session, or runs on another host")
	errForkNoWorktree    = localized.NewSentinel(clitext.HostFaultForkNoWorktree, "the new session has no worktree")
)

type sessionRestarter interface {
	RestartWithResume(name, token string) error
	RestartBridge(name string) error
}

type restarterKey struct{}

func withRestarter(ctx context.Context, restarter sessionRestarter) context.Context {
	return context.WithValue(ctx, restarterKey{}, restarter)
}

func restarterFrom(ctx context.Context) (sessionRestarter, bool) {
	restarter, ok := ctx.Value(restarterKey{}).(sessionRestarter)
	return restarter, ok && restarter != nil
}

type forkFunc func(context.Context, contracts.Input) (contracts.Result, error)

type forkerKey struct{}

func withForker(ctx context.Context, fork forkFunc) context.Context {
	return context.WithValue(ctx, forkerKey{}, fork)
}

func forkerFrom(ctx context.Context) (forkFunc, bool) {
	fork, ok := ctx.Value(forkerKey{}).(forkFunc)
	return fork, ok && fork != nil
}

func isSessionForkCommand(args []string) bool {
	return len(args) >= 2 && args[0] == nsSession && args[1] == verbFork
}

type checkpointFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

type checkpointView struct {
	Index        int              `json:"index"`
	At           string           `json:"at"`
	Turn         string           `json:"turn"`
	Text         string           `json:"text"`
	Conversation string           `json:"conversation"`
	Files        []checkpointFile `json:"files"`
}

func checkpointsVerb(name func(string) contracts.Name, cliMessages *clitext.Messages, lang languageSource, sessionStore *state.State, checkpoints *checkpoint.Store) contracts.LeafNode {
	return contracts.Leaf(name(verbCheckpoints), contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		sess, err := checkpointSession(sessionStore, input.Get(paramName))
		if err != nil {
			return contracts.Result{}, err
		}
		views, err := checkpointViews(ctx, checkpoints, sess.Worktree, sess.Incarnation)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(checkpointListing{views: views, lang: namedSessionLanguage(sessionStore, sess.Name, lang())}), nil
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

type checkpointListing struct {
	views []checkpointView
	lang  i18n.Language
}

func (listing checkpointListing) MarshalJSON() ([]byte, error) {
	return json.Marshal(listing.views)
}

func (listing checkpointListing) RenderText(cliMessages *clitext.Messages, _ i18n.Language) (string, error) {
	return formatCheckpoints(cliMessages, listing.lang, listing.views), nil
}

type forkedCheckpoint struct {
	Checkpoint int    `json:"checkpoint"`
	From       string `json:"from"`
	Name       string `json:"name"`
}

func (forked forkedCheckpoint) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return forked.Name, nil
}

func rewindVerb(name func(string) contracts.Name, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, sessionStore *state.State, sessions *sessionTable, models *ModelDiscovery) contracts.LeafNode {
	return contracts.Leaf(name(verbRewind), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, sessionGitLimit)
		defer cancel()
		return cli.Data(rewindSession(ctx, messages, cliMessages, lang(), sessionStore, sessions, models, input))
	}).Bound(sessionGitLimit).Access(sessionResource).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).ValueParam(paramTo, clitext.CmdParamSessionRewindTo, true).ValueParam(paramWhat, clitext.CmdParamSessionRewindWhat, true)
}

func rewindSession(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, sessionStore *state.State, sessions *sessionTable, models *ModelDiscovery, input contracts.Input) (string, error) {
	sess, position, err := checkpointTarget(messages, sessionStore, input)
	if err != nil {
		return "", err
	}
	what, err := rewindWhat(cliMessages, input)
	if err != nil {
		return "", err
	}
	release, ok := sessions.claimIdle(sess.Name)
	if !ok {
		return "", busyRewindError(messages, sess.Name)
	}
	defer release()
	entry, err := sessions.checkpoints.Get(ctx, sess.Worktree, sess.Incarnation, position)
	if err != nil {
		return "", err
	}
	resumeToken := ""
	if what != whatCode {
		if resumeToken, err = forkConversation(models, sess, entry, sess); err != nil {
			return "", err
		}
	}
	if what != whatConversation {
		if _, err = sessions.checkpoints.Restore(ctx, sess.Worktree, sess.Incarnation, position); err != nil {
			return "", err
		}
	}
	if what != whatCode {
		if err := restartWithConversation(ctx, messages, sess.Name, resumeToken); err != nil {
			return "", err
		}
	}
	params := clitext.Params{clitext.ParamName: sess.Name, clitext.ParamPosition: strconv.Itoa(position), clitext.ParamWhat: what}
	return replyText(cliMessages, namedSessionLanguage(sessionStore, sess.Name, lang)).Text(clitext.HostCheckpointRewound, params), nil
}

func whatValues() []string {
	return []string{whatCode, whatConversation, whatBoth}
}

func rewindWhat(cliMessages *clitext.Messages, input contracts.Input) (string, error) {
	what := input.Get(paramWhat)
	if !slices.Contains(whatValues(), what) {
		return "", &cliKeyError{messages: cliMessages, key: clitext.HostFaultWhatInvalid, params: clitext.Params{clitext.ParamChoices: clitext.Choices(whatValues())}, cause: errWhatInvalid}
	}
	return what, nil
}

func restartWithConversation(ctx context.Context, messages *hostMessages, name, token string) error {
	restarter, ok := restarterFrom(ctx)
	if !ok {
		return errRewindNeedsDaemon
	}
	if err := restarter.RestartWithResume(name, token); err != nil {
		return wrapHost(messages, err, msgCheckpointRewindResume, map[string]any{nameParam: name})
	}
	return nil
}

func undoVerb(name func(string) contracts.Name, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, sessionStore *state.State, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name(verbUndo), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		sess, err := checkpointSession(sessionStore, input.Get(paramName))
		if err != nil {
			return contracts.Result{}, err
		}
		release, ok := sessions.claimIdle(sess.Name)
		if !ok {
			return contracts.Result{}, busyRewindError(messages, sess.Name)
		}
		defer release()
		if err := sessions.checkpoints.Undo(ctx, sess.Worktree, sess.Incarnation); err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(replyText(cliMessages, namedSessionLanguage(sessionStore, sess.Name, lang())).Text(clitext.HostCheckpointUndone, clitext.Params{clitext.ParamName: sess.Name})), nil
	}).Access(sessionResource).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

func forkVerb(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbFork), contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		fork, ok := forkerFrom(ctx)
		if !ok {
			return contracts.Result{}, errForkNeedsDaemon
		}
		ctx, cancel := context.WithTimeout(ctx, sessionSpawnLimit)
		defer cancel()
		return fork(ctx, input)
	}).Bound(sessionSpawnLimit).Access(sessionResource).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionForkName, true).ValueParam(paramTo, clitext.CmdParamSessionRewindTo, true).ValueParam(paramForkAs, clitext.CmdParamSessionForkAs, false)
}

type forkHost interface {
	CreateCoordinated(ctx context.Context, spec contracts.CreateSession, vendor, model string) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
	RestartWithResume(name, token string) error
}

func (h *hub) forkSession(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return forkCheckpoint(ctx, h.messages, h, h.st, &h.sessions.checkpoints, h.models, input)
}

func forkCheckpoint(ctx context.Context, messages *hostMessages, host forkHost, sessionStore *state.State, checkpoints *checkpoint.Store, models *ModelDiscovery, input contracts.Input) (contracts.Result, error) {
	source, err := checkpointSession(sessionStore, input.Get(paramName))
	if err != nil {
		return contracts.Result{}, err
	}
	index, err := checkpointIndex(messages, input.Get(paramTo))
	if err != nil {
		return contracts.Result{}, err
	}
	entry, err := checkpoints.Get(ctx, source.Worktree, source.Incarnation, index)
	if err != nil {
		return contracts.Result{}, err
	}
	if !conversationRestorable(entry) {
		return contracts.Result{}, errConversationFork
	}
	head, err := checkpoint.Head(ctx, source.Worktree)
	if err != nil {
		return contracts.Result{}, err
	}
	forkName := input.Get(paramForkAs)
	if forkName == "" {
		forkName = source.Name + forkSuffix
	}
	if _, err = host.CreateCoordinated(ctx, contracts.CreateSession{
		Name:         forkName,
		Project:      source.Project,
		Cmd:          source.Cmd,
		Backend:      source.Backend,
		Agent:        source.Agent,
		Base:         head,
		TerminalOnly: true,
	}, source.Vendor, ""); err != nil {
		return contracts.Result{}, wrapHost(messages, err, msgForkFailed, map[string]any{nameParam: source.Name})
	}
	fork, ok := sessionStore.FindSession(forkName)
	if !ok || fork.Worktree == "" {
		rollbackFork(ctx, host, forkName)
		return contracts.Result{}, wrapHost(messages, errForkNoWorktree, msgForkFailed, map[string]any{nameParam: forkName})
	}
	if err = checkpoints.Materialize(ctx, fork.Worktree, entry.Commit); err != nil {
		rollbackFork(ctx, host, forkName)
		return contracts.Result{}, wrapHost(messages, err, msgForkCheckpointNotApplied, map[string]any{nameParam: forkName, "Position": index})
	}
	token, err := forkConversation(models, source, entry, fork)
	if err != nil {
		rollbackFork(ctx, host, forkName)
		return contracts.Result{}, wrapHost(messages, err, msgForkNotTaken, map[string]any{nameParam: forkName, "Position": index})
	}
	if token != "" {
		if err = host.RestartWithResume(forkName, token); err != nil {
			rollbackFork(ctx, host, forkName)
			return contracts.Result{}, wrapHost(messages, err, msgForkNotResumed, map[string]any{nameParam: forkName})
		}
	}
	return contracts.DataResult(forkedCheckpoint{Checkpoint: index, From: source.Name, Name: forkName}), nil
}

type checkpointTaker interface {
	Take(ctx context.Context, dir, key string, meta checkpoint.Meta) (checkpoint.Entry, error)
}

func (h *hub) takeCheckpoint(ctx context.Context, sess state.Session, turnID, text string) {
	if !checkpointable(sess) {
		return
	}
	current, ok := h.st.FindSession(sess.Name)
	if !ok {
		current = sess
	}
	end := h.persists.begin()
	defer end()
	meta := checkpoint.Meta{Turn: turnID, Text: text, Conversation: conversationPosition(h.models, current)}
	if _, err := h.checkpoints.Take(context.WithoutCancel(ctx), sess.Worktree, sess.Incarnation, meta); err != nil {
		warnLive(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), msgWarnSessionCheckpoint, map[string]any{nameParam: sess.Name, detailParam: err})
	}
}

func rollbackFork(ctx context.Context, host forkHost, name string) {
	_, err := host.Close(context.WithoutCancel(ctx), name, true)
	logCleanup(err)
}

func conversationRestorable(entry checkpoint.Entry) bool {
	return entry.Conversation != "" && entry.Conversation != noConversation
}

func conversationStore(models *ModelDiscovery, sess state.Session) (conversation.Store, error) {
	kind := sess.Vendor
	if kind == "" {
		launched, err := launchVendor(models, "", sess.ModelID, sess.Cmd)
		if err != nil {
			return conversation.Store{}, err
		}
		kind = launched
	}
	home, err := os.UserHomeDir()
	return conversation.Store{Backend: kind, Home: home}, err
}

func conversationPosition(models *ModelDiscovery, sess state.Session) string {
	store, err := conversationStore(models, sess)
	if err != nil {
		return noConversation
	}
	position, err := store.Position(backendDir(sess), sess.ResumeToken)
	if err != nil {
		return noConversation
	}
	return position
}

func forkConversation(models *ModelDiscovery, source state.Session, entry checkpoint.Entry, target state.Session) (string, error) {
	if !conversationRestorable(entry) {
		return "", errConversationRestore
	}
	store, err := conversationStore(models, source)
	if err != nil {
		return "", err
	}
	token, err := conversation.NewToken()
	if err != nil {
		return "", err
	}
	return store.Fork(backendDir(source), source.ResumeToken, entry.Conversation, backendDir(target), token)
}

func backendDir(sess state.Session) string {
	dir := sess.Dir
	if dir == "" {
		dir = sess.Worktree
	}
	return resolveBackendDir(dir)
}

func checkpointable(sess state.Session) bool {
	return sess.Worktree != "" && !sess.Scratch && sess.Host == ""
}

func checkpointSession(sessionStore *state.State, name string) (state.Session, error) {
	sess, ok := sessionStore.FindSession(name)
	if !ok {
		return state.Session{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	if !checkpointable(sess) {
		return state.Session{}, &sessionNotCheckpointableError{Name: name}
	}
	return sess, nil
}

type sessionNotCheckpointableError struct {
	Name string
}

func (e *sessionNotCheckpointableError) Error() string {
	return fmt.Sprintf("session %q %s", e.Name, errNotCheckpointable.Error())
}

func (e *sessionNotCheckpointableError) Unwrap() error {
	return errNotCheckpointable
}

func (e *sessionNotCheckpointableError) Notice() contracts.Notice {
	return namedNotice(contracts.CodeSessionNotCheckpointable, e.Name)
}

func (e *sessionNotCheckpointableError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgSessionNotCheckpointable, map[string]any{nameParam: e.Name})
}

func checkpointTarget(messages *hostMessages, sessionStore *state.State, input contracts.Input) (state.Session, int, error) {
	sess, err := checkpointSession(sessionStore, input.Get(paramName))
	if err != nil {
		return state.Session{}, 0, err
	}
	index, err := checkpointIndex(messages, input.Get(paramTo))
	return sess, index, err
}

func checkpointIndex(messages *hostMessages, raw string) (int, error) {
	index, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || index < 1 {
		return 0, wrapHost(messages, errCheckpointNumber, msgCheckpointIndex, map[string]any{"Got": raw})
	}
	return index, nil
}

func busyRewindError(messages *hostMessages, name string) error {
	return &hostWrapError{failure: localized.Wrap(messages, i18n.English, nil, catalogKey(msgSessionTurnInFlight), localized.Params{nameParam: name})}
}

func checkpointViews(ctx context.Context, checkpoints *checkpoint.Store, worktree, key string) ([]checkpointView, error) {
	views := make([]checkpointView, 0)
	entries, err := checkpoints.List(ctx, worktree, key)
	if err != nil || len(entries) == 0 {
		return views, err
	}
	current, err := checkpoints.Current(ctx, worktree)
	if err != nil {
		return nil, err
	}
	for position, entry := range entries {
		next := current
		if position+1 < len(entries) {
			next = entries[position+1].Commit
		}
		changes, err := checkpoints.Changes(ctx, worktree, entry.Commit, next)
		if err != nil {
			return nil, err
		}
		files := make([]checkpointFile, 0, len(changes))
		for _, change := range changes {
			files = append(files, checkpointFile{Path: change.Path, Added: change.Added, Removed: change.Removed})
		}
		views = append(views, checkpointView{
			Index:        entry.Index,
			At:           entry.At.Local().Format(checkpointTimeFmt),
			Turn:         entry.Turn,
			Text:         entry.Text,
			Conversation: entry.Conversation,
			Files:        files,
		})
	}
	return views, nil
}

func formatCheckpoints(cliMessages *clitext.Messages, lang i18n.Language, views []checkpointView) string {
	if len(views) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostCheckpointNone, nil)
	}
	var text strings.Builder
	for _, view := range views {
		fmt.Fprintf(&text, "%d  %s  %s\n", view.Index, view.At, view.Text)
		for _, file := range view.Files {
			fmt.Fprintf(&text, "      %s  +%d -%d\n", file.Path, file.Added, file.Removed)
		}
	}
	return strings.TrimRight(text.String(), "\n")
}
