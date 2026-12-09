package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/plugins/terminal"
	"github.com/Herrscherd/herrscher/plugins/terminal/tui"
)

var errNotAvailableFromTerminal = errors.New("not available from the terminal")

type attachedDaemon struct {
	messages     *clitext.Messages
	hostMessages *host.Messages
	lang         i18n.Language
	done         <-chan struct{}
	send         func(argv []string) (string, error)
	launch       func(name string) []string
	instance     string
	events       chan tui.RoutedEvent

	mu        sync.Mutex
	sessions  []contracts.SessionInfo
	fetched   time.Time
	channelOf map[string]string
	nameOf    map[string]string
}

const sessionCacheTTL = time.Second

func newAttachedDaemonState(messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, done <-chan struct{}, events chan tui.RoutedEvent) *attachedDaemon {
	return &attachedDaemon{
		messages:     messages,
		hostMessages: hostMessages,
		lang:         lang,
		done:         done,
		events:       events,
		channelOf:    make(map[string]string),
		nameOf:       make(map[string]string),
	}
}

func newAttachedDaemon(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, instance, statePath string, lang i18n.Language) (*attachedDaemon, error) {
	stream, err := host.SubscribeDaemonEvents(ctx, hostMessages, layout, instance)
	if err != nil {
		return nil, err
	}
	daemon := newAttachedDaemonState(messages, hostMessages, lang, ctx.Done(), make(chan tui.RoutedEvent, attachBuffer))
	daemon.instance = instance
	daemon.send = func(argv []string) (string, error) {
		call, cancel := context.WithTimeout(ctx, attachTimeout)
		defer cancel()
		return host.DaemonDispatch(call, hostMessages, layout, instance, argv)
	}
	daemon.launch = func(name string) []string { return attachedLaunch(ctx, statePath, name) }
	daemon.refresh()
	go daemon.pump(stream)
	return daemon, nil
}

func (a *attachedDaemon) pump(stream <-chan host.DaemonEvent) {
	defer close(a.events)
	for event := range stream {
		if event.Err != nil {
			a.refuse(event)
			return
		}
		if isHiddenFromTUI(event) {
			continue
		}
		conv := contracts.Conversation{Gateway: kindTerminal, ID: a.channelFor(event.Session)}
		select {
		case a.events <- tui.RoutedEvent{Conv: conv, Event: event.Event}:
		case <-a.done:
			return
		}
	}
}

func (a *attachedDaemon) refuse(event host.DaemonEvent) {
	conv := contracts.Conversation{Gateway: kindTerminal, ID: a.channelFor(event.Session)}
	notice := contracts.NoticeOf(event.Err)
	select {
	case a.events <- tui.RoutedEvent{Conv: conv, Event: contracts.Event{T: eventwire.EventNotice, Notice: &notice}}:
	case <-a.done:
	}
}

func isHiddenFromTUI(event host.DaemonEvent) bool {
	return event.T == eventwire.EventCaughtUp || (event.T == eventwire.EventGap && event.Value != eventwire.GapExpired)
}

func (a *attachedDaemon) channelFor(session string) string {
	a.mu.Lock()
	channel, ok := a.channelOf[session]
	a.mu.Unlock()
	if ok {
		return channel
	}
	a.refresh()
	a.mu.Lock()
	defer a.mu.Unlock()
	if ch, ok := a.channelOf[session]; ok {
		return ch
	}
	return session
}

func (a *attachedDaemon) refresh() {
	infos, err := a.fetchSessions()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fetched = time.Now()
	if err != nil {
		return
	}
	channelOf := make(map[string]string, len(infos))
	nameOf := make(map[string]string, len(infos))
	for i := range infos {
		info := &infos[i]
		channelOf[info.Name] = info.ChannelID
		nameOf[info.ChannelID] = info.Name
	}
	a.sessions, a.channelOf, a.nameOf = infos, channelOf, nameOf
}

func (a *attachedDaemon) fetchSessions() ([]contracts.SessionInfo, error) {
	out, err := a.dispatch([]string{verbSession, "info", argJSON})
	if err != nil {
		return nil, err
	}
	var infos []contracts.SessionInfo
	if err := json.Unmarshal([]byte(out), &infos); err != nil {
		return nil, err
	}
	return infos, nil
}

func (a *attachedDaemon) dispatch(argv []string) (string, error) {
	return a.send(argv)
}

type attachRunner struct {
	log     *slog.Logger
	connect func(ctx context.Context, layout host.RuntimeLayout, instance, statePath string, lang i18n.Language) (*attachedDaemon, error)
	run     func(ctx context.Context, cancel context.CancelFunc, messages *clitext.Messages, backend tui.Backend, opts ...tui.Option) error
}

func newAttachRunner(messages *clitext.Messages, hostMessages *host.Messages, log *slog.Logger) attachRunner {
	connect := func(ctx context.Context, layout host.RuntimeLayout, instance, statePath string, lang i18n.Language) (*attachedDaemon, error) {
		return newAttachedDaemon(ctx, layout, messages, hostMessages, instance, statePath, lang)
	}
	return attachRunner{log: log, connect: connect, run: tui.Run}
}

func (r attachRunner) runAttached(ctx context.Context, layout host.RuntimeLayout, instance, statePath string, opts ...tui.Option) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	daemon, err := r.connect(ctx, layout, instance, statePath, clitext.ClientLanguage())
	if err != nil {
		return err
	}
	return withClientLog(r.log, clientLogPath(statePath), func() error {
		return r.run(ctx, cancel, daemon.messages, daemon, append([]tui.Option{tui.Logger(r.log), tui.Language(daemon.lang), tui.Notices(terminal.RenderNotice)}, opts...)...)
	})
}

func clientLogPath(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), "client.log")
}

const maxLogFileBytes = 1 << 20

func withClientLog(log *slog.Logger, path string, run func() error) error {
	if err := rotateClientLog(path); err != nil {
		log.Warn("client log rotation failed, appending to the current file", "path", path, "err", err)
	}
	restore, err := redirectStderrCapped(path, maxLogFileBytes)
	if err != nil {
		log.Warn("client log unavailable, stderr stays on the terminal", "path", path, "err", err)
		return run()
	}
	return errors.Join(run(), restore())
}

func rotateClientLog(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() <= maxLogFileBytes {
		return nil
	}
	return os.Rename(path, path+".1")
}

func (a *attachedDaemon) Frontend() <-chan tui.RoutedEvent { return a.events }

func (a *attachedDaemon) Sessions() []contracts.SessionInfo {
	a.mu.Lock()
	fresh := time.Since(a.fetched) < sessionCacheTTL
	sessions := a.sessions
	a.mu.Unlock()
	if fresh {
		return sessions
	}
	a.refresh()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessions
}

func (a *attachedDaemon) Submit(channel, text string, attachments []tui.Attachment) {
	a.mu.Lock()
	name, ok := a.nameOf[channel]
	a.mu.Unlock()
	if !ok {
		a.refresh()
		a.mu.Lock()
		name, ok = a.nameOf[channel]
		a.mu.Unlock()
	}
	if !ok {
		a.notify(channel, clitext.AttachNoSession, nil)
		return
	}
	argv := append([]string{verbSession, "send", argName, name, "--origin", terminal.Kind}, cli.FlagArg("text", text)...)
	if len(attachments) > 0 {
		paths := make([]string, 0, len(attachments))
		for _, at := range attachments {
			paths = append(paths, at.Path)
		}
		payload, err := json.Marshal(paths)
		if err == nil {
			argv = append(argv, "--attachments", string(payload))
		}
	}
	if _, err := a.dispatch(argv); err != nil {
		a.notify(channel, clitext.ErrorLine, clitext.Params{clitext.ParamMessage: err.Error()})
	}
}

func (a *attachedDaemon) notify(channel string, key clitext.Key, params clitext.Params) {
	select {
	case a.events <- tui.RoutedEvent{
		Conv:  contracts.Conversation{Gateway: kindTerminal, ID: channel},
		Event: contracts.Event{T: cmdStatus, Text: render(a.messages, a.lang, key, params)},
	}:
	default:
	}
}

func (a *attachedDaemon) Dispatch(args []string) (string, error) {
	if len(args) == 0 || (!attachedVerbs()[args[0]] && !terminal.ReadOnlyCommand(args)) {
		verb := ""
		if len(args) > 0 {
			verb = args[0]
		}
		return "", renderError(a.messages, a.lang, errNotAvailableFromTerminal, clitext.AttachNotAvailable, clitext.Params{clitext.ParamVerb: strconv.Quote(verb)})
	}
	return a.dispatch(withTerminalOnly(args))
}

func attachedVerbs() map[string]bool {
	return map[string]bool{verbSession: true, "agent": true}
}

func withTerminalOnly(args []string) []string {
	if len(args) < 2 || args[0] != verbSession || args[1] != "create" {
		return args
	}
	for _, a := range args {
		if a == "--gateways" || a == "--terminal_only" {
			return args
		}
	}
	return append(append([]string(nil), args...), "--terminal_only")
}

func (a *attachedDaemon) Close(name string, force bool) (string, error) {
	argv := []string{verbSession, "close", argName, name}
	if force {
		argv = append(argv, "--force")
	}
	return a.dispatch(argv)
}

func (a *attachedDaemon) Resume(name string) (string, error) {
	return a.dispatch([]string{verbSession, "resume", argName, name})
}

func (a *attachedDaemon) Seen(name string) {
	if _, err := a.dispatch([]string{verbSession, "seen", argName, name}); err != nil {
		slog.Debug("review mark not cleared", "session", name, "error", err)
	}
}

func attachedLaunch(ctx context.Context, statePath, name string) []string {
	argv := append(createTaskSession(ctx, name), "--shared")
	dir, err := os.Getwd()
	if err != nil {
		return argv
	}
	if project := host.LaunchProject(ctx, statePath, dir); project != "" {
		argv = append(argv, "--project", project)
	}
	return argv
}

func (a *attachedDaemon) StartSession() (string, error) {
	name := terminal.DefaultSessionName(a.Sessions())
	if _, err := a.dispatch(a.launch(name)); err != nil {
		return "", err
	}
	a.refresh()
	return name, nil
}

func (a *attachedDaemon) Overview() (string, error) {
	return a.dispatch([]string{verbSession, "overview"})
}

func (a *attachedDaemon) Interrupt(name string) bool {
	_, err := a.dispatch([]string{verbSession, "interrupt", argName, name})
	return err == nil
}

func (a *attachedDaemon) Pick(channel, value string) bool {
	sessions := a.Sessions()
	for index := range sessions {
		if sessions[index].ChannelID != channel {
			continue
		}
		_, err := a.dispatch(append([]string{verbSession, "pick", argName, sessions[index].Name}, cli.FlagArg("value", value)...))
		return err == nil
	}
	return false
}

func (a *attachedDaemon) Scrollback(name string) ([]contracts.ScrollbackLine, error) {
	out, err := a.dispatch([]string{verbSession, "scrollback", argName, name})
	if err != nil {
		return nil, err
	}
	var lines []contracts.ScrollbackLine
	if out == "" {
		return lines, nil
	}
	if err := json.Unmarshal([]byte(out), &lines); err != nil {
		return nil, err
	}
	return lines, nil
}

func (a *attachedDaemon) Commands() []tui.CommandSpec {
	out, err := a.dispatch([]string{"commands", argJSON})
	if err != nil {
		return nil
	}
	specs, err := tui.ParseCommandSpecs([]byte(out), terminal.OperatorVerb)
	if err != nil {
		return nil
	}
	return specs
}
