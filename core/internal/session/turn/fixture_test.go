package turn

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
)

const (
	testSession  = "s1"
	testCapacity = 8
	testPatience = 2 * time.Second
	wireCapacity = 32
)

type neverQuiet struct{}

func (neverQuiet) Active() bool                      { return false }
func (neverQuiet) Holds(contracts.Notice, bool) bool { return false }
func (neverQuiet) HoldsEvent(contracts.Event) bool   { return false }
func (neverQuiet) Arm(func())                        {}

type screen struct {
	mu     sync.Mutex
	events []contracts.Event
}

func (*screen) Manifest() contracts.Manifest { return contracts.Manifest{Kind: "oak"} }

func (*screen) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (*screen) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (*screen) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (*screen) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

func (s *screen) Emit(event contracts.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *screen) of(kind contracts.EventType) []contracts.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return eventsOf(s.events, kind)
}

type tally struct{ started, completed, abandoned int }

func (c *tally) TurnStarted()   { c.started++ }
func (c *tally) TurnCompleted() { c.completed++ }
func (c *tally) TurnAbandoned() { c.abandoned++ }

type fixture struct {
	*Engine

	spoken    *voice.Voice
	backlog   *backlog.Backlog
	link      *bridgelink.Link
	heard     chan contracts.Event
	says      chan contracts.Event
	screen    *screen
	counts    *tally
	lines     []record.Line
	traces    []record.Trace
	completed []string
	projects  []string
	resolved  []gateway.Message

	allowance Allowance
	left      bool
	unsigned  bool
	published func(contracts.Event)

	mu     sync.Mutex
	events []contracts.Event
	turns  int

	compacting func()
}

type muteCompaction struct{ compaction.Voice }

func (muteCompaction) Fail(context.Context, compaction.Failure) {}

func newFixture() *fixture {
	fx := &fixture{
		heard:     make(chan contracts.Event, wireCapacity),
		says:      make(chan contracts.Event, wireCapacity),
		screen:    &screen{},
		counts:    &tally{},
		published: func(contracts.Event) {},

		compacting: func() {},
	}
	fx.link = bridgelink.New(fx.heard, fx.says)
	log := slog.New(slog.DiscardHandler)
	followers := audience.New("", audience.Following{Gateways: []plugin.GatewaySet{{Gateway: fx.screen}}})
	signature := voice.NewSignature("run-1", "agent-1")
	tongue := voice.NewTongue(clitext.NewMessages(), nil, func() i18n.Language { return i18n.English })
	files := outfiles.NewBox(outfiles.Needs{Log: log})
	sent := delivery.New(delivery.Needs{
		Session: testSession, Audience: followers, Quiet: neverQuiet{}, Stamp: signature.Stamp,
		Language: tongue.Language, Spoken: tongue.Spoken, After: time.After, Log: log,
	})
	spoken := voice.New(voice.Needs{
		Session: testSession, Audience: followers, Delivery: sent, Quiet: neverQuiet{},
		Signature: signature, Tongue: tongue, Files: files, Publish: fx.publish, Log: log,
	})
	fx.spoken = spoken
	fx.backlog = backlog.New(backlog.Needs{
		Session: testSession, Capacity: testCapacity, Patience: testPatience,
		Refusal: func() pause.Reason { return fx.allowance.Reason }, DayCap: func() {},
		Voice: spoken, Announce: fx.publish, Text: tongue.Text, Now: time.Now, After: time.After, Log: log,
	})
	fx.Engine = New(Needs{
		Session: testSession, Link: fx.link, Backlog: fx.backlog, Voice: spoken, Signature: signature, Tongue: tongue, Delivery: sent,
		Compaction: compaction.NewRunner(compaction.Needs{
			Session: testSession, Policy: &compaction.Policy{}, Percent: func() int { return 0 },
			Model: func() compaction.Model {
				fx.compacting()
				return compaction.Model{}
			},
			Voice: muteCompaction{}, Log: log,
		}),
		SignIns: signinwait.NewGate(signinwait.Needs{
			Pending: fx.pendingSignIns, Arrival: func() <-chan struct{} { return nil },
			Ask:    func(context.Context, []string) func(context.Context) { return func(context.Context) {} },
			GiveUp: func(context.Context, []string) {}, Limit: time.Minute, WithdrawWait: time.Second,
		}),
		Book: record.New(record.Needs{
			Write: func(line record.Line) error { fx.lines = append(fx.lines, line); return nil },
			Trace: func(_ context.Context, trace record.Trace) { fx.traces = append(fx.traces, trace) },
			Marks: completionMarks{fx: fx},
			Now:   time.Now, Log: log,
		}),
		Files:       files,
		Allowance:   func() Allowance { return fx.allowance },
		KeepsAccess: func() bool { return !fx.left },
		Attachments: fx.resolve,
		Project:     func(project string) { fx.projects = append(fx.projects, project) },
		Identify:    fx.identify,
		Counters:    fx.counts,
		Log:         log,
	})
	return fx
}

func (fx *fixture) publish(event contracts.Event) {
	fx.published(event)
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.events = append(fx.events, event)
}

func (fx *fixture) shown(kind contracts.EventType) []contracts.Event {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return eventsOf(fx.events, kind)
}

func (fx *fixture) pendingSignIns(context.Context) []string {
	if fx.unsigned {
		return []string{"drive"}
	}
	return nil
}

func (fx *fixture) resolve(_ context.Context, message gateway.Message) []string {
	fx.resolved = append(fx.resolved, message)
	return []string{"/tmp/" + message.Attachments[0].Filename}
}

func (fx *fixture) identify() string {
	fx.turns++
	return "turn-" + strconv.Itoa(fx.turns)
}

func (fx *fixture) start(t *testing.T) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		fx.Run(ctx)
	}()
	stop := func() {
		cancel()
		<-ended
	}
	t.Cleanup(stop)
	synctest.Wait()
	return stop
}

func (fx *fixture) send(t *testing.T, item backlog.Item) {
	t.Helper()
	if err := fx.backlog.Send(item); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
}

func (fx *fixture) say(events ...contracts.Event) {
	for index := range events {
		fx.says <- events[index]
	}
	synctest.Wait()
}

func (fx *fixture) hangUp() {
	fx.link.HangUp()
	synctest.Wait()
}

func (fx *fixture) hearing(t *testing.T) contracts.Event {
	t.Helper()
	select {
	case event := <-fx.heard:
		return event
	default:
		t.Fatal("the agent heard nothing")
		return contracts.Event{}
	}
}

func (fx *fixture) hearsNothing(t *testing.T) {
	t.Helper()
	select {
	case event := <-fx.heard:
		t.Fatalf("the agent heard %+v, want nothing", event)
	default:
	}
}

func (fx *fixture) leftTheQueue() map[string][]contracts.QueueOp {
	left := make(map[string][]contracts.QueueOp)
	changes := fx.shown(contracts.EventQueue)
	for index := range changes {
		queue := bodyAs[contracts.QueueEvent](changes[index])
		if op := queue.Op; op == contracts.QueueTaken || op == contracts.QueueDropped {
			left[queue.MessageID] = append(left[queue.MessageID], op)
		}
	}
	return left
}

func (fx *fixture) abandoned() []string {
	var texts []string
	events := fx.shown(contracts.EventAbandoned)
	for index := range events {
		texts = append(texts, textOf(events[index]))
	}
	return texts
}

func eventsOf(events []contracts.Event, kind contracts.EventType) []contracts.Event {
	var kept []contracts.Event
	for index := range events {
		if events[index].Body.Type() == kind {
			kept = append(kept, events[index])
		}
	}
	return kept
}

func message(text string) backlog.Item {
	return backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: text}}}
}

func reply(text string) contracts.Event {
	return contracts.Event{Body: contracts.ReplyEvent{Text: text}}
}

type completionMarks struct{ fx *fixture }

func (completionMarks) Opened(context.Context, string, string) {}

func (completionMarks) Finished(string, string) {}

func (m completionMarks) Completed(turnID string, fromSession bool) {
	m.fx.completed = append(m.fx.completed, fmt.Sprintf("%s %t", turnID, fromSession))
}

func (completionMarks) Failed(string) {}

func (completionMarks) Interrupted(string, string) {}

func (completionMarks) Settled(string) {}
