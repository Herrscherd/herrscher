package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fanRecorder struct {
	mu          sync.Mutex
	inbound     []contracts.Message
	emitted     []contracts.Event
	posted      []string
	upserts     int
	statuses    []string
	readChannel string
	hosts       []string
}

func (f *fanRecorder) feed(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inbound = append(f.inbound, contracts.Message{ID: "m", ChannelID: "c", Content: text, AuthorName: "you"})
}

func (f *fanRecorder) feedFrom(text, authorID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inbound = append(f.inbound, contracts.Message{ID: "m", ChannelID: "c", Content: text, AuthorName: "you", AuthorID: authorID})
}

func (f *fanRecorder) feedMsg(m contracts.Message) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inbound = append(f.inbound, m)
}
func (f *fanRecorder) Enabled() bool          { return true }
func (f *fanRecorder) DefaultChannel() string { return "c" }
func (f *fanRecorder) EnsureChannel(context.Context, string, string) (contracts.Channel, error) {
	return contracts.Channel{ID: "c"}, nil
}

func (f *fanRecorder) Read(_ context.Context, channelID string, _ int, _ string) ([]contracts.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readChannel = channelID
	out := f.inbound
	f.inbound = nil
	return out, nil
}
func (f *fanRecorder) Unreact(context.Context, string, string, string) error { return nil }
func (f *fanRecorder) UpsertStatusMessage(_ context.Context, _, _, content string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upserts++
	f.statuses = append(f.statuses, content)
	return "", nil
}

func (f *fanRecorder) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "rec", AttachmentHosts: f.hosts}
}

func (f *fanRecorder) Post(_ context.Context, _ contracts.Conversation, text string) (contracts.MessageID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posted = append(f.posted, text)
	return "", nil
}

func (f *fanRecorder) Reply(ctx context.Context, _ contracts.Conversation, _ contracts.MessageID, text string) (contracts.MessageID, error) {
	return f.Post(ctx, contracts.Conversation{}, text)
}

func (f *fanRecorder) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (f *fanRecorder) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

type sinkRecorder struct{ fanRecorder }

func (s *sinkRecorder) Emit(e contracts.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitted = append(s.emitted, e)
}

func TestDriverFanOutToAllBoundGateways(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		b := &fanRecorder{}
		a.feed("hello")

		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := testDriver(driverNeeds{
			name:      "s1",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}, contracts.GatewaySet{Gateway: b, Reader: b}),
			link:      bridgelink.New(toBridge, fromBridge),
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		synctest.Wait()
		select {
		case in := <-toBridge:
			if in.T != eventwire.EventInput || in.Text != "hello" {
				t.Fatalf("driver wrote %+v, want input/hello", in)
			}
		default:
			t.Fatal("driver did not pump input to bridge")
		}
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "world", Done: true}

		requireSettled(t, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return len(a.posted) == 1 && a.posted[0] == "world"
		}, "reply fanned to the first gateway")
		requireSettled(t, func() bool {
			b.mu.Lock()
			defer b.mu.Unlock()
			return len(b.posted) == 1 && b.posted[0] == "world"
		}, "reply fanned to the second gateway")
	})
}

func TestDriverPollsSessionChannel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := testDriver(driverNeeds{
			name:      "s1",
			channel:   "sess-chan",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
			link:      bridgelink.New(toBridge, fromBridge),
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		requireSettled(t, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.readChannel == "sess-chan"
		}, "driver polls the session's own channel, not the gateway default")
	})
}

type failingReader struct {
	fanRecorder

	left int
}

func (f *failingReader) Read(ctx context.Context, channelID string, limit int, after string) ([]contracts.Message, error) {
	f.mu.Lock()
	if f.left > 0 {
		f.left--
		f.mu.Unlock()
		return nil, errors.New("429 rate limited")
	}
	f.mu.Unlock()
	return f.fanRecorder.Read(ctx, channelID, limit, after)
}

func TestDriverDoesNotReplayHistoryWhenCursorInitFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &failingReader{left: 1}
		a.feed("marrant tu fonctionne encore?")
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := testDriver(driverNeeds{
			name:      "s1",
			channel:   "sess-chan",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
			link:      bridgelink.New(toBridge, fromBridge),
		})

		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		startDriver(ctx, t, d)

		select {
		case in := <-toBridge:
			t.Fatalf("history replayed as a fresh turn: %+v", in)
		case <-ctx.Done():
		}
	})
}

func TestDriverNonEventSinkPostsOnlyFinalReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		a.feed("hello")
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		if got := <-toBridge; got.T != eventwire.EventInput || got.Text != "hello" {
			t.Fatalf("driver wrote %+v, want input/hello", got)
		}
		fromBridge <- contracts.Event{T: eventwire.EventStatus, Text: "running"}
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "world", Done: true}

		requireSettled(t, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return len(a.posted) == 1 && a.posted[0] == "world"
		}, "final reply posted")

		a.mu.Lock()
		defer a.mu.Unlock()
		if a.upserts != 0 || len(a.statuses) != 0 {
			t.Fatalf("non-EventSink gateway must not render progress; upserts=%d statuses=%v", a.upserts, a.statuses)
		}
	})
}

func TestDriverResolvesAttachmentsOntoInput(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	if err := os.MkdirAll(bridge.StagingRoot(), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(bridge.StagingRoot(), "turnloop")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(dir, "paste.png")
	if err := os.WriteFile(img, []byte("PNG"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(img)
	if err != nil {
		t.Fatal(err)
	}
	img = resolved
	a := &fanRecorder{}
	a.feedMsg(contracts.Message{
		ID: "m", ChannelID: "c", Content: "look", AuthorName: "you",
		Attachments: []contracts.Attachment{{Filename: "paste.png", URL: "file://" + img, ContentType: "image/png"}},
	})
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	got := <-toBridge
	if got.T != eventwire.EventInput || got.Text != "look" {
		t.Fatalf("want input/look, got %+v", got)
	}
	if len(got.Attachments) != 1 || got.Attachments[0] != img {
		t.Fatalf("input must carry the resolved attachment path %q, got %v", img, got.Attachments)
	}
}

func TestDriverEmitsAbandonedOnHangup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		rec := &sinkRecorder{}
		a.feed("hello")

		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		link := bridgelink.New(toBridge, fromBridge)
		d := testDriver(driverNeeds{
			name:      "s1",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}, contracts.GatewaySet{Gateway: rec, Reader: rec}),
			link:      link,
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		if got := <-toBridge; got.T != eventwire.EventInput || got.Text != "hello" {
			t.Fatalf("driver wrote %+v, want input/hello", got)
		}
		link.HangUp()

		requireSettled(t, func() bool {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			n := len(rec.emitted)
			return n >= 2 && rec.emitted[0].T == eventwire.EventHuman && rec.emitted[n-1].T == eventwire.EventAbandoned
		}, "abandoned signal fanned to the EventSink gateway")

		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.posted) != 0 {
			t.Fatalf("non-EventSink gateway must post nothing on abandon; got %v", a.posted)
		}
	})
}

func TestDriverPickForwardsWithoutOpeningTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		if err := d.Engine.Pick("2"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		select {
		case got := <-toBridge:
			if got.T != eventwire.EventPick || got.Value != "2" {
				t.Fatalf("driver forwarded %+v, want pick/2", got)
			}
		default:
			t.Fatal("Pick was not forwarded to the bridge")
		}
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "picked", Done: true}
		requireSettled(t, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return len(a.posted) == 1 && a.posted[0] == "picked" && a.upserts == 0
		}, "pick reply posted without opening a progress view")
	})
}

func TestPickRegistryRoutesToLiveSession(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	a := &fanRecorder{}
	a.feed("ping")
	sock := tmpSock(t)
	acc, err := acceptCtl(sock)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(acc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go runSession(ctx, sessionTab, acc, nil, driverNeeds{
		name:      "pickreg",
		following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
		warnings:  io.Discard,
	})

	c := dialCtl(t, sock)
	defer obs.CloseRead(c)
	gotInput(t, c, "ping")
	if !testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, approvals: approvalTab, sessions: sessionTab}).Pick("pickreg", "1") {
		t.Fatal("Pick must route to the session that is serving its control socket")
	}
	if testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, approvals: approvalTab, sessions: sessionTab}).Pick("does-not-exist", "1") {
		t.Fatal("Pick must report false for an unknown session")
	}
}

func TestSeedEnqueuesInput(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	d := testDriver(driverNeeds{name: "beta", link: bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1))})
	sessionTab.register(d)
	defer sessionTab.unregister(d)

	if !sessionTab.Seed("beta", "finir le module") {
		t.Fatal("Seed should return true for a live session")
	}
	if q, ok := d.Backlog.Next(); ok {
		if q.Event.T != eventwire.EventInput || q.Event.Text != "finir le module" || q.Event.Who != "handoff" {
			t.Fatalf("unexpected frame: %+v", q.Event)
		}
	} else {
		t.Fatal("no frame enqueued")
	}
	if sessionTab.Seed("ghost", "x") {
		t.Fatal("Seed should return false for an unknown session")
	}
}

func TestSeedAndWaitReturnsReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		toBridge := make(chan contracts.Event, 8)
		from := make(chan contracts.Event, 8)
		d := testDriver(driverNeeds{name: "solo", link: bridgelink.New(toBridge, from)})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.Engine.Run(ctx)

		go func() {
			<-toBridge
			from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "j'ai appris X"}
		}()

		reply, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "crée un ModuleScript Greeter", TurnID: newTurnID()})
		if err != nil || reply != "j'ai appris X" {
			t.Fatalf("SeedAndWait = %q, %v; want %q, nil", reply, err, "j'ai appris X")
		}
	})
}

func TestSeedAndWaitAbandonOnCancel(t *testing.T) {
	toBridge := make(chan contracts.Event, 8)
	from := make(chan contracts.Event, 8)
	d := testDriver(driverNeeds{name: "solo", link: bridgelink.New(toBridge, from)})
	ctx, cancel := context.WithCancel(context.Background())
	go d.Engine.Run(ctx)
	go func() {
		<-toBridge
		cancel()
	}()

	if _, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "tâche", TurnID: newTurnID()}); err == nil {
		t.Fatal("expected an error on cancel")
	}
}

func participantJournal(t *testing.T, path string) func(string) {
	t.Helper()
	return func(personID string) {
		if _, err := state.AppendParticipant(discardLogger(), path, personID); err != nil {
			t.Error(err)
		}
	}
}

func TestDriverJournalsParticipants(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		a.feedFrom("hi", "u1")
		journal := filepath.Join(t.TempDir(), "demo.log")
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := testDriver(driverNeeds{
			name:      "s1",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
			link:      bridgelink.New(toBridge, fromBridge),
			sink:      sessionSink{Participant: participantJournal(t, journal)},
		})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		requireSettled(t, func() bool {
			ids := state.ReadParticipants(discardLogger(), journal)
			return len(ids) == 1 && ids[0] == "u1"
		}, "author journaled for /session who")
	})
}

func TestDriverFIFOSerializesTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		a.feed("first")
		a.feed("second")
		toBridge := make(chan contracts.Event, 8)
		fromBridge := make(chan contracts.Event, 8)
		d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		if got := <-toBridge; got.Text != "first" {
			t.Fatalf("first frame = %+v", got)
		}
		synctest.Wait()
		select {
		case got := <-toBridge:
			t.Fatalf("second frame %+v pumped before first turn completed", got)
		default:
		}
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "r1", Done: true}
		if got := <-toBridge; got.Text != "second" {
			t.Fatalf("second frame = %+v, want second after reply{done}", got)
		}
	})
}

func TestDriverResetMidTurnDoesNotEndTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		rec := &sinkRecorder{}
		a.feed("first")
		a.feed("second")

		toBridge := make(chan contracts.Event, 8)
		fromBridge := make(chan contracts.Event, 8)
		d := testDriver(driverNeeds{
			name:      "s1",
			following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}, contracts.GatewaySet{Gateway: rec, Reader: rec}),
			link:      bridgelink.New(toBridge, fromBridge),
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		startDriver(ctx, t, d)

		if got := <-toBridge; got.Text != "first" {
			t.Fatalf("first frame = %+v", got)
		}

		fromBridge <- contracts.Event{T: eventwire.EventReset}
		fromBridge <- contracts.Event{T: eventwire.EventChunk, Text: "x"}

		requireSettled(t, func() bool {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			return len(rec.emitted) == 3 &&
				rec.emitted[0].T == eventwire.EventHuman &&
				rec.emitted[1].T == eventwire.EventReset && rec.emitted[2].T == eventwire.EventChunk
		}, "human, reset and chunk fanned to EventSink before reply")

		synctest.Wait()
		select {
		case got := <-toBridge:
			t.Fatalf("second frame %+v pumped before reply{done}: reset ended the turn", got)
		default:
		}

		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "r1", Done: true}
		if got := <-toBridge; got.Text != "second" {
			t.Fatalf("second frame = %+v, want second after reply{done}", got)
		}
	})
}

func requireSettled(t *testing.T, cond func() bool, what string) {
	t.Helper()
	synctest.Wait()
	if !cond() {
		t.Fatalf("not true once every goroutine was idle: %s", what)
	}
}

func TestRunSessionReconnectsAndResumes(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	a := &fanRecorder{}
	a.feed("q1")
	sock := tmpSock(t)
	acc, err := acceptCtl(sock)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer obs.CloseRead(acc)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go runSession(ctx, sessionTab, acc, nil, driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
		warnings:  io.Discard,
	})

	c1 := dialCtl(t, sock)
	gotInput(t, c1, "q1")
	obs.CloseRead(c1)

	a.feed("q2")
	c2 := dialCtl(t, sock)
	defer obs.CloseRead(c2)
	gotInput(t, c2, "q2")
}

func TestRunSessionReconnectsAfterCompletedTurn(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	a := &fanRecorder{}
	a.feed("q1")
	sock := tmpSock(t)
	acc, err := acceptCtl(sock)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer obs.CloseRead(acc)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go runSession(ctx, sessionTab, acc, nil, driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
		warnings:  io.Discard,
	})

	c1 := dialCtl(t, sock)
	gotInput(t, c1, "q1")
	if err := c1.Write(contracts.Event{T: eventwire.EventReply, Text: "r1", Done: true}); err != nil {
		t.Fatalf("write reply: %v", err)
	}
	waitUntil(t, "the reply to complete the turn", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.posted) == 1 && a.posted[0] == "r1"
	})
	obs.CloseRead(c1)

	a.feed("q2")
	c2 := dialCtl(t, sock)
	defer obs.CloseRead(c2)
	gotInput(t, c2, "q2")
}

func tmpSock(t *testing.T) string { t.Helper(); return testSocketPath(t, "h.sock") }

func dialCtl(t *testing.T, sock string) *control.Conn {
	t.Helper()
	c, err := control.Dial(sock)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return c
}

func gotInput(t *testing.T, c *control.Conn, want string) {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		obs.LogCleanup(c.Scan(func(e contracts.Event) error {
			if e.T == eventwire.EventInput {
				got <- e.Text
				return errStopScan
			}
			return nil
		}))
	}()
	select {
	case g := <-got:
		if g != want {
			t.Fatalf("input = %q, want %q", g, want)
		}
	case <-time.After(asyncWaitGuard):
		t.Fatalf("timed out waiting for input %q", want)
	}
}

var errStopScan = stopScanError{}

type stopScanError struct{}

func (stopScanError) Error() string { return "stop" }

func TestFanOutPrefersRoutedEventSink(t *testing.T) {
	rec := &routedRec{}
	d := testDriver(driverNeeds{name: "s1", channel: "chan-1", following: followedBy(contracts.GatewaySet{Gateway: rec})})

	d.Voice.Show(context.Background(), contracts.Event{T: eventwire.EventChunk, Text: "hi"})

	if len(rec.convs) != 1 {
		t.Fatalf("EmitTo not called once: %+v", rec.convs)
	}
	if rec.convs[0].ID != "chan-1" || rec.convs[0].Gateway != "term" {
		t.Fatalf("wrong conversation: %+v", rec.convs[0])
	}
	if rec.plainCalls != 0 {
		t.Fatalf("Emit should not be called when RoutedEventSink is present")
	}
}

type routedRec struct {
	convs      []contracts.Conversation
	plainCalls int
}

func (r *routedRec) Manifest() contracts.Manifest { return contracts.Manifest{Kind: "term"} }
func (r *routedRec) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (r *routedRec) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (r *routedRec) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (r *routedRec) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}
func (r *routedRec) Emit(contracts.Event) { r.plainCalls++ }
func (r *routedRec) EmitTo(c contracts.Conversation, _ contracts.Event) {
	r.convs = append(r.convs, c)
}

type recordingCoord struct {
	reqs      []contracts.HandoffRequest
	delegates []contracts.DelegateRequest
	reports   []contracts.ReportRequest
	merges    []contracts.MergeRequest
	seals     []contracts.SealRequest
	fanouts   []contracts.FanOutRequest
	routes    []contracts.RouteRequest
}

func (r *recordingCoord) Handoff(_ context.Context, req contracts.HandoffRequest) (string, error) {
	r.reqs = append(r.reqs, req)
	return req.ToAgent + "-s", nil
}

func (r *recordingCoord) Delegate(_ context.Context, req contracts.DelegateRequest) (string, error) {
	r.delegates = append(r.delegates, req)
	return req.ToAgent + "-w", nil
}

func (r *recordingCoord) Report(_ context.Context, req contracts.ReportRequest) (string, error) {
	r.reports = append(r.reports, req)
	return "lead", nil
}

func (r *recordingCoord) Merge(_ context.Context, req contracts.MergeRequest) (string, error) {
	r.merges = append(r.merges, req)
	return "lead", nil
}

func (r *recordingCoord) Seal(_ context.Context, req contracts.SealRequest) (string, error) {
	r.seals = append(r.seals, req)
	return req.FromSession, nil
}

func (r *recordingCoord) FanOut(_ context.Context, req contracts.FanOutRequest) ([]string, error) {
	r.fanouts = append(r.fanouts, req)
	spawned := make([]string, len(req.Tasks))
	for i := range req.Tasks {
		spawned[i] = req.ToAgent + "-w"
	}
	return spawned, nil
}

func (r *recordingCoord) Route(_ context.Context, req contracts.RouteRequest) (string, string, error) {
	r.routes = append(r.routes, req)
	return "netter", req.FromSession + "-netter", nil
}

type erroringCoord struct{ err error }

func (e *erroringCoord) Handoff(context.Context, contracts.HandoffRequest) (string, error) {
	return "", e.err
}

func (e *erroringCoord) Delegate(context.Context, contracts.DelegateRequest) (string, error) {
	return "", e.err
}

func (e *erroringCoord) Report(context.Context, contracts.ReportRequest) (string, error) {
	return "", e.err
}

func (e *erroringCoord) Merge(context.Context, contracts.MergeRequest) (string, error) {
	return "", e.err
}

func (e *erroringCoord) Seal(context.Context, contracts.SealRequest) (string, error) {
	return "", e.err
}

func (e *erroringCoord) FanOut(context.Context, contracts.FanOutRequest) ([]string, error) {
	return nil, e.err
}

func (e *erroringCoord) Route(context.Context, contracts.RouteRequest) (string, string, error) {
	return "", "", e.err
}

func TestSubmitEnqueuesAnInputFrame(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	d := testDriver(driverNeeds{name: "s1"})
	sessionTab.register(d)
	defer sessionTab.unregister(d)

	if sessionTab.Submit(t.Context(), "s1", contracts.Inbound{Author: "leo", Text: "fix the login bug"}) != nil {
		t.Fatal("Submit reported no live session for a registered driver")
	}
	if q, ok := d.Backlog.Next(); ok {
		if q.Event.T != eventwire.EventInput || q.Event.Who != "leo" || q.Event.Text != "fix the login bug" {
			t.Fatalf("queued %+v, want an input frame from leo", q.Event)
		}
	} else {
		t.Fatal("Submit queued nothing")
	}
}

func TestSubmitOnUnknownSessionReportsFalse(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	if sessionTab.Submit(t.Context(), "nobody-home", contracts.Inbound{Text: "hi"}) == nil {
		t.Fatal("Submit reported success for an unregistered session")
	}
}

func TestSubmitJournalsTheAuthor(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	dir := t.TempDir()
	participants := filepath.Join(dir, "participants")
	d := testDriver(driverNeeds{name: "s2", sink: sessionSink{Participant: participantJournal(t, participants)}})
	sessionTab.register(d)
	defer sessionTab.unregister(d)

	if err := sessionTab.Submit(t.Context(), "s2", contracts.Inbound{Author: "leo", AuthorID: "42", Text: "hi"}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	mustTake(t, d.Backlog)
	b, err := os.ReadFile(participants)
	if err != nil || !strings.Contains(string(b), "42") {
		t.Fatalf("author id not journalled: %q err=%v", b, err)
	}
}
