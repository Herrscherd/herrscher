package terminal

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/attach"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/plugins/terminal/tui"
)

const (
	attachBuffer    = 256
	attachTimeout   = 30 * time.Second
	sessionCacheTTL = time.Second
	verbSession     = "session"
	verbAgent       = "agent"
	argName         = "--name"
	argJSON         = "--json"
)

type attachFrontend struct{}

func init() {
	attach.Register(attachFrontend{})
}

func (attachFrontend) Attach(ctx context.Context, req attach.Request) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	daemon, err := newAttachedDaemon(ctx, req, clitext.ClientLanguage())
	if err != nil {
		return err
	}
	return req.Captured(func() error {
		return tui.Run(ctx, cancel, daemon.messages, daemon, daemon.options(req)...)
	})
}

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

func newAttachedDaemon(ctx context.Context, req attach.Request, lang i18n.Language) (*attachedDaemon, error) {
	stream, err := host.SubscribeDaemonEvents(ctx, req.HostMessages, req.Layout, req.Instance)
	if err != nil {
		return nil, err
	}
	daemon := newAttachedDaemonState(req.Messages, req.HostMessages, lang, ctx.Done(), make(chan tui.RoutedEvent, attachBuffer))
	daemon.instance = req.Instance
	daemon.send = func(argv []string) (string, error) {
		call, cancel := context.WithTimeout(ctx, attachTimeout)
		defer cancel()
		return host.DaemonDispatch(call, req.HostMessages, req.Layout, req.Instance, argv)
	}
	daemon.launch = func(name string) []string { return req.Launch(ctx, name) }
	daemon.refresh()
	go daemon.pump(stream)
	return daemon, nil
}

func (a *attachedDaemon) options(req attach.Request) []tui.Option {
	opts := []tui.Option{tui.Logger(req.Log), tui.Language(a.lang), tui.Notices(RenderNotice)}
	if req.Window != nil {
		opts = append(opts, tui.OpenOn(req.Window.Session, req.Window.Text))
	}
	return opts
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
		conv := contracts.Conversation{Gateway: Kind, ID: a.channelFor(event.Session)}
		select {
		case a.events <- tui.RoutedEvent{Conv: conv, Event: event.Event}:
		case <-a.done:
			return
		}
	}
}

func (a *attachedDaemon) refuse(event host.DaemonEvent) {
	conv := contracts.Conversation{Gateway: Kind, ID: a.channelFor(event.Session)}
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
	argv := append([]string{verbSession, "send", argName, name, "--origin", Kind}, cli.FlagArg("text", text)...)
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
		Conv:  contracts.Conversation{Gateway: Kind, ID: channel},
		Event: contracts.Event{T: eventwire.EventStatus, Text: render(a.messages, a.lang, key, params)},
	}:
	default:
	}
}

func (a *attachedDaemon) Dispatch(args []string) (string, error) {
	if len(args) == 0 || (!attachedVerbs()[args[0]] && !ReadOnlyCommand(args)) {
		verb := ""
		if len(args) > 0 {
			verb = args[0]
		}
		return "", a.renderError(errNotAvailableFromTerminal, clitext.AttachNotAvailable, clitext.Params{clitext.ParamVerb: strconv.Quote(verb)})
	}
	return a.dispatch(withTerminalOnly(args))
}

func (a *attachedDaemon) renderError(cause error, key clitext.Key, params clitext.Params) error {
	text, err := a.messages.Text(a.lang, key, params)
	if err != nil {
		return err
	}
	return renderedError{text: text, cause: cause}
}

func render(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	translator := messages.For(lang)
	text := translator.Text(key, clitext.Printable(params))
	if err := translator.Err(); err != nil {
		slog.Error("render message", "key", key, "err", err)
	}
	return text
}

type renderedError struct {
	text  string
	cause error
}

func (e renderedError) Error() string { return e.text }

func (e renderedError) Unwrap() error { return e.cause }

func attachedVerbs() map[string]bool {
	return map[string]bool{verbSession: true, verbAgent: true}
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

func (a *attachedDaemon) StartSession() (string, error) {
	name := DefaultSessionName(a.Sessions())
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
	specs, err := tui.ParseCommandSpecs([]byte(out), OperatorVerb)
	if err != nil {
		return nil
	}
	return specs
}
