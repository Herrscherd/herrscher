package voice

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/outbox"
)

const (
	testMaxBytes int64 = 1 << 20
	testTurn           = "turn-7"
	testWait           = 5 * time.Second
	testProject        = "alpha"
)

type quietHours struct{ running bool }

func (q quietHours) Active() bool { return q.running }

func (q quietHours) Holds(notice contracts.Notice, agreement bool) bool {
	return q.running && !agreement && notice.Code != contracts.CodeMCPSignInRequired
}

func (q quietHours) HoldsEvent(event contracts.Event) bool {
	return eventview.Of(event).Notice != nil && q.Holds(*eventview.Of(event).Notice, false)
}

func (quietHours) Arm(func()) {}

type screen struct {
	kind   string
	events []contracts.Event
	calls  []string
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
	s.events = append(s.events, event)
	s.calls = append(s.calls, "emit")
}

type noticeScreen struct {
	screen

	refuse   bool
	notified chan contracts.Notice
}

func newNoticeScreen() *noticeScreen {
	return &noticeScreen{screen: screen{kind: "oak"}, notified: make(chan contracts.Notice, 1)}
}

func (s *noticeScreen) Notify(_ context.Context, _ contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if s.refuse {
		return "", errors.New("gateway down")
	}
	s.notified <- notice
	return "", nil
}

type fileScreen struct {
	screen

	texts []string
	names []string
	fault error
}

func newFileScreen() *fileScreen {
	return &fileScreen{screen: screen{kind: "banyan"}}
}

func (s *fileScreen) SendFiles(_ context.Context, _ contracts.Conversation, _ contracts.MessageID, text string, files []contracts.OutboundFile) (contracts.MessageID, error) {
	s.calls = append(s.calls, "send")
	s.texts = append(s.texts, text)
	for _, file := range files {
		s.names = append(s.names, file.Name)
	}
	return "", s.fault
}

type fixture struct {
	*Voice

	published []contracts.Event
}

type setting struct {
	gateways []gateway.Gateway
	levels   map[string]string
	quiet    bool
	root     string
	routes   noticeroute.Policy
}

func voiceIn(t *testing.T, setting setting) *fixture {
	t.Helper()
	sets := make([]plugin.GatewaySet, 0, len(setting.gateways))
	for _, chatGateway := range setting.gateways {
		sets = append(sets, plugin.GatewaySet{Gateway: chatGateway})
	}
	log := slog.New(slog.DiscardHandler)
	hours := quietHours{running: setting.quiet}
	followers := audience.New("", audience.Following{Gateways: sets, Levels: setting.levels})
	signature := NewSignature("run-1", "agent-1")
	tongue := NewTongue(clitext.NewMessages(), nil, speaking(i18n.French))
	made := &fixture{}
	made.Voice = New(Needs{
		Session:  "s1",
		Audience: followers,
		Delivery: delivery.New(delivery.Needs{
			Session: "s1", Audience: followers, Quiet: hours, Stamp: signature.Stamp,
			Language: tongue.Language, Spoken: tongue.Spoken, After: time.After, Log: log,
			Routing: func() noticeroute.Policy { return setting.routes },
			PlaceOf: func(surface string) noticeroute.Place {
				return noticeroute.Place{Surface: surface, Project: testProject}
			},
			Origin: func() noticeroute.Origin { return made.Voice.Origin() },
		}),
		Quiet:     hours,
		Signature: signature,
		Tongue:    tongue,
		Files:     outfiles.NewBox(outfiles.Needs{Root: setting.root, MaxBytes: testMaxBytes, Log: log}),
		Senders:   outfiles.SendersOf(setting.gateways),
		Publish:   func(event contracts.Event) { made.published = append(made.published, event) },
		Log:       log,
	})
	return made
}

func voiceTo(t *testing.T, gateways ...gateway.Gateway) *fixture {
	t.Helper()
	return voiceIn(t, setting{gateways: gateways, root: t.TempDir()})
}

func quietVoiceTo(t *testing.T, gateways ...gateway.Gateway) *fixture {
	t.Helper()
	return voiceIn(t, setting{gateways: gateways, root: t.TempDir(), quiet: true})
}

func speaking(lang i18n.Language) func() i18n.Language {
	return func() i18n.Language { return lang }
}

func fromElsewhere() contracts.Conversation {
	return contracts.Conversation{Gateway: "elsewhere"}
}

func accountNotice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
}

func frameWithPicture(t *testing.T, root string) contracts.TurnFilesEvent {
	t.Helper()
	dir, err := outbox.NewTurnDir(root, "chan")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.png")
	if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	return contracts.TurnFilesEvent{
		Dir:     dir,
		Files:   []contracts.OutboundFile{{Path: path, Name: "a.png", ContentType: "image/png"}},
		Refused: []string{"big.bin"},
	}
}

func typesOf(events []contracts.Event) []contracts.EventType {
	types := make([]contracts.EventType, 0, len(events))
	for index := range events {
		types = append(types, events[index].Body.Type())
	}
	return types
}
