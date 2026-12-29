package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const (
	watchVerb      = "watch"
	watchMoneyDigs = 4
)

var (
	errWatchMissingName = errors.New("session watch needs --name")
	errWatchBadSince    = errors.New("session watch --since needs a seq number")
	errWatchDaemonLost  = errors.New("the daemon stopped answering")
)

type watchOptions struct {
	name      string
	since     *string
	history   *string
	sinceTurn *string
	asJSON    bool
}

type eventSubscriber func(ctx context.Context, cursor protocol.EventCursor) (<-chan daemonlink.Event, error)

func runAttach(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	return runSessionWatch(ctx, layout, messages, watchVerb, args)
}

func runSessionWatch(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, verb string, args []string) error {
	lang := clitext.ClientLanguage()
	input, err := host.ParseSessionFollow(messages, args)
	if err != nil {
		return cli.Localize(messages, err, lang)
	}
	if len(input.Rest) > 0 {
		return renderError(messages, lang, errUnknownArgument, clitext.FlagUnknown, clitext.Params{clitext.ParamCommand: verbSession + " " + verb, clitext.ParamName: strconv.Quote(input.Rest[0])})
	}
	opts := watchOptionsFrom(input)
	if opts.name == "" {
		return renderError(messages, lang, errWatchMissingName, clitext.HostErrMissingName, nil)
	}
	if flag := blankWatchFlag(input); flag != "" {
		return renderError(messages, lang, errWatchEmptyValue, clitext.SessionWatchEmptyValue, clitext.Params{clitext.ParamArg: flag})
	}
	if opts.conflicts() {
		return renderError(messages, lang, errWatchConflict, clitext.SessionWatchConflict, nil)
	}
	cursor, err := opts.cursor()
	if err != nil {
		return renderError(messages, lang, errWatchBadSince, clitext.SessionWatchBadSince, clitext.Params{clitext.ParamArg: strconv.Quote(*opts.since)})
	}
	var selector turnSelector
	if opts.replays() {
		selector, err = opts.turnSelector()
		if err != nil {
			return renderError(messages, lang, err, clitext.SessionWatchBadHistory, clitext.Params{clitext.ParamArg: strconv.Quote(*opts.history)})
		}
	}
	instance, err := daemonclient.ServedInstance(statedir.DefaultStatePath(), "")
	if err != nil {
		return errortext.Localize(messages, lang, err)
	}
	subscribe := func(ctx context.Context, cursor protocol.EventCursor) (<-chan daemonlink.Event, error) {
		return daemonlink.Subscribe(ctx, layout, instance, cursor)
	}
	follow := sessionFollow{view: newWatchView(os.Stdout, messages, lang, opts.asJSON), cursor: cursor}
	if selector != nil {
		follow.history = historyReplay(ctx, layout, messages, lang, opts, selector)
	}
	return follow.run(ctx, subscribe)
}

func watchOptionsFrom(input command.Input) watchOptions {
	return watchOptions{
		name:      input.Get(host.SessionWatchParamName),
		since:     optionalValue(input, host.SessionWatchParamSince),
		history:   optionalValue(input, host.SessionWatchParamHistory),
		sinceTurn: optionalValue(input, host.SessionWatchParamSinceTurn),
		asJSON:    input.JSON,
	}
}

func optionalValue(input command.Input, name string) *string {
	value, given := input.Lookup(name)
	if !given {
		return nil
	}
	return &value
}

func blankWatchFlag(input command.Input) string {
	for _, name := range []string{host.SessionWatchParamSince, host.SessionWatchParamHistory, host.SessionWatchParamSinceTurn} {
		if value, given := input.Lookup(name); given && value == "" {
			return "--" + name
		}
	}
	return ""
}

func (o *watchOptions) cursor() (protocol.EventCursor, error) {
	cursor := protocol.EventCursor{Session: host.SessionSlug(o.name)}
	if o.since == nil {
		return cursor, nil
	}
	after, err := strconv.ParseUint(*o.since, 10, 64)
	if err != nil {
		return cursor, err
	}
	cursor.Since = &after
	return cursor, nil
}

type followStep int

const overtakenLimit = 256

const (
	stepContinue followStep = iota
	stepResume
	stepClosed
)

type sessionFollow struct {
	view         *watchView
	cursor       protocol.EventCursor
	seen         uint64
	overtaken    map[uint64]bool
	history      func() (replayPlan, error)
	hidden       map[string]bool
	muteUntagged bool
}

func (f *sessionFollow) run(ctx context.Context, subscribe eventSubscriber) error {
	for {
		step, err := f.attach(ctx, subscribe)
		if err != nil || step != stepResume {
			return err
		}
	}
}

func (f *sessionFollow) attach(ctx context.Context, subscribe eventSubscriber) (followStep, error) {
	attached, detach := context.WithCancel(ctx)
	defer detach()
	stream, err := subscribe(attached, f.resumeCursor())
	if err != nil {
		return stepClosed, err
	}
	if f.history != nil {
		if err := f.replay(); err != nil {
			return stepClosed, err
		}
	}
	return f.follow(ctx, stream)
}

func (f *sessionFollow) follow(ctx context.Context, stream <-chan daemonlink.Event) (followStep, error) {
	for {
		select {
		case <-ctx.Done():
			return stepClosed, f.view.finish()
		case event, open := <-stream:
			if !open {
				return stepClosed, f.view.lost(f.seen)
			}
			if event.Err != nil {
				return stepClosed, event.Err
			}
			step, err := f.take(&event)
			if err != nil || step != stepContinue {
				return step, err
			}
		}
	}
}

func (f *sessionFollow) resumeCursor() protocol.EventCursor {
	if f.seen == 0 {
		return f.cursor
	}
	seen := f.seen
	return protocol.EventCursor{Session: f.cursor.Session, Since: &seen}
}

func (f *sessionFollow) takeOvertaking(event *daemonlink.Event) error {
	if event.Seq <= f.seen || f.overtaken[event.Seq] {
		return nil
	}
	if f.overtaken == nil {
		f.overtaken = make(map[uint64]bool)
	}
	if len(f.overtaken) >= overtakenLimit {
		delete(f.overtaken, slices.Min(slices.Collect(maps.Keys(f.overtaken))))
	}
	f.overtaken[event.Seq] = true
	return f.view.show(event)
}

func (f *sessionFollow) take(event *daemonlink.Event) (followStep, error) {
	if gap, isGap := event.Body.(contracts.GapEvent); isGap && gap.Reason == contracts.GapDropped {
		return stepResume, nil
	}
	if event.Session != f.cursor.Session {
		return stepContinue, nil
	}
	switch event.Body.(type) {
	case contracts.GapEvent, contracts.CaughtUpEvent:
		return stepContinue, f.view.show(event)
	case contracts.StatusCoordinationEvent:
		if f.hides(event) {
			return stepContinue, nil
		}
		return stepContinue, f.takeOvertaking(event)
	}
	if event.Seq <= f.seen {
		return stepContinue, nil
	}
	f.seen = event.Seq
	maps.DeleteFunc(f.overtaken, func(seq uint64, _ bool) bool { return seq <= f.seen })
	if f.hides(event) {
		return stepContinue, nil
	}
	closed, isClosed := event.Body.(contracts.ClosedEvent)
	if !isClosed {
		return stepContinue, f.view.show(event)
	}
	if closed.Reason == contracts.ClosedRenamed && closed.Text != "" {
		f.cursor.Session = closed.Text
		return stepContinue, f.view.show(event)
	}
	return stepClosed, f.view.show(event)
}

type watchView struct {
	out      io.Writer
	messages *clitext.Messages
	lang     i18n.Language
	asJSON   bool
	midLine  bool
	streamed bool
	calls    timeline.Recorder
}

func newWatchView(out io.Writer, messages *clitext.Messages, lang i18n.Language, asJSON bool) *watchView {
	return &watchView{out: out, messages: messages, lang: lang, asJSON: asJSON}
}

func (p *watchView) show(event *daemonlink.Event) error {
	if p.asJSON {
		line, err := json.Marshal(event)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(p.out, "%s\n", line)
		return err
	}
	return p.render(event)
}

func (p *watchView) render(event *daemonlink.Event) error {
	if p.calls.Replays(event.Event) {
		return nil
	}
	if err := p.settleCalls(event); err != nil {
		return err
	}
	switch body := event.Body.(type) {
	case contracts.HumanEvent:
		p.streamed = false
		return p.line(clitext.SessionWatchHuman, clitext.Params{clitext.ParamName: body.Who, clitext.ParamMessage: body.Text})
	case contracts.ChunkEvent:
		p.streamed = true
		p.midLine = !strings.HasSuffix(body.Text, "\n")
		_, err := io.WriteString(p.out, body.Text)
		return err
	case contracts.StatusTextEvent:
		return p.status(body.Text)
	case contracts.StatusToolEvent:
		return p.status(body.Text)
	case contracts.SubagentEvent:
		return p.line(clitext.SessionWatchSubagent, clitext.Params{clitext.ParamName: body.Subagent.Name, clitext.ParamState: body.Subagent.State})
	case contracts.NoticeEvent:
		return p.notice(&body.Notice)
	case contracts.ProjectEvent:
		return p.notice(body.Notice)
	case contracts.BackendNoticeEvent:
		return p.backendNotice(body.Code)
	case contracts.ReplyEvent:
		return p.reply(body)
	case contracts.AbandonedEvent:
		return p.line(clitext.SessionWatchAbandoned, nil)
	case contracts.ClosedEvent:
		return p.closed(event, body)
	case contracts.GapEvent:
		return p.line(clitext.SessionWatchGap, nil)
	case contracts.CaughtUpEvent:
		return p.caughtUp(event, body)
	}
	return nil
}

func (p *watchView) status(text string) error {
	if text == "" {
		return nil
	}
	return p.line(clitext.SessionWatchStatus, clitext.Params{clitext.ParamMessage: text})
}

func (p *watchView) notice(notice *contracts.Notice) error {
	if notice == nil {
		return nil
	}
	return p.line(clitext.SessionWatchNotice, clitext.Params{clitext.ParamMessage: clitext.RenderNotice(p.lang, *notice)})
}

func (p *watchView) backendNotice(code int) error {
	if code < 0 || code > math.MaxUint16 {
		return nil
	}
	return p.notice(&contracts.Notice{Code: contracts.Code(code)})
}

func (p *watchView) settleCalls(event *daemonlink.Event) error {
	calls, err := p.calls.Settle(event.Event, timeline.AtToolDone)
	if errors.Is(err, timeline.ErrFull) {
		if lineErr := p.line(clitext.ToolBound, clitext.Params{clitext.ParamLimit: timeline.MaxCalls}); lineErr != nil {
			return lineErr
		}
	}
	return p.printCalls(calls)
}

func (p *watchView) printCalls(calls []timeline.Call) error {
	for index := range calls {
		text, err := clitext.ToolCallText(p.messageText, p.lang, calls[index])
		if err != nil {
			return err
		}
		if err := p.write(text); err != nil {
			return err
		}
	}
	return nil
}

func (p *watchView) closed(event *daemonlink.Event, closed contracts.ClosedEvent) error {
	if closed.Reason == contracts.ClosedRenamed {
		return p.line(clitext.SessionWatchRenamed, clitext.Params{clitext.ParamName: event.Session, clitext.ParamTo: closed.Text})
	}
	return p.line(clitext.SessionWatchClosed, clitext.Params{clitext.ParamName: event.Session})
}

func (p *watchView) caughtUp(event *daemonlink.Event, caught contracts.CaughtUpEvent) error {
	switch caught.State {
	case contracts.CaughtUpIdle:
		return p.line(clitext.SessionWatchIdle, clitext.Params{clitext.ParamName: event.Session})
	case contracts.CaughtUpEmpty:
		return p.line(clitext.SessionWatchEmpty, clitext.Params{clitext.ParamName: event.Session})
	case contracts.CaughtUpRunning:
		return nil
	}
	return nil
}

func (p *watchView) reply(reply contracts.ReplyEvent) error {
	if !p.streamed && reply.Text != "" {
		if err := p.raw(reply.Text + "\n"); err != nil {
			return err
		}
	}
	p.streamed = false
	return p.line(clitext.SessionWatchDone, clitext.Params{
		clitext.ParamIn:   clitext.FormatNumber(p.lang, float64(reply.TokensIn), 0),
		clitext.ParamOut:  clitext.FormatNumber(p.lang, float64(reply.Tokens), 0),
		clitext.ParamCost: "$" + clitext.FormatNumber(p.lang, reply.Cost, watchMoneyDigs),
	})
}

func (p *watchView) line(key clitext.Key, params clitext.Params) error {
	text, err := p.messageText(key, params)
	if err != nil {
		return err
	}
	return p.write(text)
}

func (p *watchView) messageText(key clitext.Key, params clitext.Params) (string, error) {
	return p.messages.Text(p.lang, key, params)
}

func (p *watchView) write(text string) error {
	if p.midLine {
		text = "\n" + text
	}
	return p.raw(text + "\n")
}

func (p *watchView) raw(text string) error {
	p.midLine = !strings.HasSuffix(text, "\n")
	_, err := io.WriteString(p.out, text)
	return err
}

func (p *watchView) finish() error {
	if p.midLine && !p.asJSON {
		return p.raw("\n")
	}
	return nil
}

func (p *watchView) lost(seen uint64) error {
	if err := p.finish(); err != nil {
		return err
	}
	return renderError(p.messages, p.lang, errWatchDaemonLost, clitext.SessionWatchDaemonLost, clitext.Params{clitext.ParamSeq: strconv.FormatUint(seen, 10)})
}
