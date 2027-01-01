package live

import (
	"context"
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
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

const (
	banyan       = "banyan"
	cypress      = "cypress"
	testCapacity = 1
	testPatience = time.Second
	wireCapacity = 32
)

type neverQuiet struct{}

func (neverQuiet) Active() bool                      { return false }
func (neverQuiet) Holds(contracts.Notice, bool) bool { return false }
func (neverQuiet) HoldsEvent(contracts.Event) bool   { return false }
func (neverQuiet) Arm(func())                        {}

type uncounted struct{}

func (uncounted) TurnStarted()   {}
func (uncounted) TurnCompleted() {}
func (uncounted) TurnAbandoned() {}

var _ gateway.NoticeSink = (*screen)(nil)

type screen struct {
	kind string

	mu     sync.Mutex
	events []contracts.Event
	codes  []contracts.Code
}

func (s *screen) Manifest() contracts.Manifest { return contracts.Manifest{Kind: s.kind} }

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

func (s *screen) Notify(_ context.Context, _ contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes = append(s.codes, notice.Code)
	return "", nil
}

func (s *screen) noticed() []contracts.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]contracts.Code(nil), s.codes...)
}

func (s *screen) projects() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var projects []string
	for index := range s.events {
		if body, ok := s.events[index].Body.(contracts.ProjectEvent); ok {
			projects = append(projects, body.Project)
		}
	}
	return projects
}

func (s *screen) texts(kind contracts.EventType) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return textsOf(s.events, kind)
}

type salonReader struct {
	gateway.ChannelReader

	mu      sync.Mutex
	after   []string
	batches [][]gateway.Message
}

func (r *salonReader) Read(_ context.Context, _ string, _ int, after string) ([]gateway.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.after = append(r.after, after)
	if len(r.batches) == 0 {
		return nil, nil
	}
	batch := r.batches[0]
	r.batches = r.batches[1:]
	return batch, nil
}

func (r *salonReader) firstRead() (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.after) == 0 {
		return "", false
	}
	return r.after[0], true
}

type fixture struct {
	*Session

	link   *bridgelink.Link
	heard  chan contracts.Event
	says   chan contracts.Event
	screen *screen

	mu     sync.Mutex
	events []contracts.Event
	warned []clitext.Key
	turns  int
}

func newFixture(name string, configure func(*Needs)) *fixture {
	fx := &fixture{
		heard:  make(chan contracts.Event, wireCapacity),
		says:   make(chan contracts.Event, wireCapacity),
		screen: &screen{kind: banyan},
	}
	fx.link = bridgelink.New(fx.heard, fx.says)
	log := slog.New(slog.DiscardHandler)
	english := func() i18n.Language { return i18n.English }
	needs := Needs{
		Name:        name,
		Incarnation: "run-1",
		Following:   audience.Following{Gateways: []plugin.GatewaySet{{Gateway: fx.screen}}},
		Link:        fx.link,
		Messages:    clitext.NewMessages(),
		Operator:    english,
		ErrorText:   func(_ i18n.Language, err error) string { return err.Error() },
		Publish:     fx.publish,
		Quiet:       neverQuiet{},
		Files:       outfiles.NewBox(outfiles.Needs{Log: log}),
		Capacity:    testCapacity,
		Patience:    testPatience,
		DayCap:      func() {},
		Allowance:   func() turn.Allowance { return turn.Allowance{} },
		Compaction: Compaction{
			Policy:  &compaction.Policy{},
			Percent: func() int { return 0 },
			Model:   func() compaction.Model { return compaction.Model{} },
			Record:  func(context.Context, []compaction.StageRun) {},
		},
		Book:     record.New(record.Needs{Now: time.Now, Log: log}),
		Identify: fx.identify,
		Counters: uncounted{},
		Warn:     fx.warn,
		Now:      time.Now,
		After:    time.After,
		Log:      log,
	}
	configure(&needs)
	fx.Session = New(needs)
	return fx
}

func plain(*Needs) {}

func (fx *fixture) publish(event contracts.Event) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.events = append(fx.events, event)
}

func (fx *fixture) shown(kind contracts.EventType) []string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return textsOf(fx.events, kind)
}

func (fx *fixture) warn(_ i18n.Language, _ error, key clitext.Key, _ clitext.Params) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.warned = append(fx.warned, key)
}

func (fx *fixture) warnings() []clitext.Key {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return append([]clitext.Key(nil), fx.warned...)
}

func (fx *fixture) identify() string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.turns++
	return "turn-" + strconv.Itoa(fx.turns)
}

func (fx *fixture) start(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		fx.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-ended
	})
	synctest.Wait()
}

func (fx *fixture) hears(t *testing.T, text string) {
	t.Helper()
	select {
	case event := <-fx.heard:
		if event.Body.Type() != contracts.EventInput || eventview.Of(event).Text != text {
			t.Fatalf("the agent heard %s %q, want the message %q", event.Body.Type(), eventview.Of(event).Text, text)
		}
	default:
		t.Fatalf("the agent heard nothing, want %q", text)
	}
}

func (fx *fixture) queued() []string {
	var texts []string
	waiting := fx.Backlog.Waiting()
	for index := range waiting {
		texts = append(texts, waiting[index].Text)
	}
	return texts
}

func textsOf(events []contracts.Event, kind contracts.EventType) []string {
	var texts []string
	for index := range events {
		if eventview.Of(events[index]).Type == kind {
			texts = append(texts, eventview.Of(events[index]).Text)
		}
	}
	return texts
}

func human(id, text string) gateway.Message {
	return gateway.Message{ID: id, AuthorName: "Shan", AuthorID: "u1", Content: text}
}

func readIn(chatGateway *screen, channel string, reader gateway.ChannelReader) audience.Following {
	return audience.Following{
		Gateways: []plugin.GatewaySet{{Gateway: chatGateway, Reader: reader}},
		Salons:   map[string]string{chatGateway.kind: channel},
	}
}
