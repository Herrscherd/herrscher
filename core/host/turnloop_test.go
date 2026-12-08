package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/control"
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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}, {Gateway: b, Reader: b}}, toBridge, fromBridge, io.Discard)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		d.channel = "sess-chan"

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		d.channel = "sess-chan"

		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		go d.run(ctx)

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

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
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.run(ctx)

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}, {Gateway: rec, Reader: rec}}, toBridge, fromBridge, io.Discard)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

		if got := <-toBridge; got.T != eventwire.EventInput || got.Text != "hello" {
			t.Fatalf("driver wrote %+v, want input/hello", got)
		}
		d.hangup <- struct{}{}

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

		d.Pick("2")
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
	approvalTab := newApprovalTable(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	a := &fanRecorder{}
	a.feed("ping")
	sock := tmpSock(t)
	acc, err := acceptCtl(sock)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead(acc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go RunSession(ctx, sessionTab, "pickreg", "", []contracts.GatewaySet{{Gateway: a, Reader: a}}, acc, "", nil, nil, sessionSink{}, nil, io.Discard)

	c := dialCtl(t, sock)
	defer closeRead(c)
	gotInput(t, c, "ping")
	if !testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, approvals: approvalTab, sessions: sessionTab}).Pick("pickreg", "1") {
		t.Fatal("Pick must route to the session that is serving its control socket")
	}
	if testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, approvals: approvalTab, sessions: sessionTab}).Pick("does-not-exist", "1") {
		t.Fatal("Pick must report false for an unknown session")
	}
}

func TestSeedEnqueuesInput(t *testing.T) {
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "beta", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	sessionTab.register("beta", d)
	defer sessionTab.unregister("beta", d)

	if !sessionTab.Seed("beta", "finir le module") {
		t.Fatal("Seed should return true for a live session")
	}
	select {
	case q := <-d.queue:
		if q.ev.T != eventwire.EventInput || q.ev.Text != "finir le module" || q.ev.Who != "handoff" {
			t.Fatalf("unexpected frame: %+v", q.ev)
		}
	default:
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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "solo", nil, toBridge, from, io.Discard)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.pump(ctx)

		go func() {
			<-toBridge
			from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "j'ai appris X"}
		}()

		reply, ok := d.SeedAndWait(ctx, "crée un ModuleScript Greeter")
		if !ok || reply != "j'ai appris X" {
			t.Fatalf("SeedAndWait = %q, %v; want %q, true", reply, ok, "j'ai appris X")
		}
	})
}

func TestSeedAndWaitAbandonOnCancel(t *testing.T) {
	toBridge := make(chan contracts.Event, 8)
	from := make(chan contracts.Event, 8)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "solo", nil, toBridge, from, io.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	go d.pump(ctx)
	go func() {
		<-toBridge
		cancel()
	}()

	if _, ok := d.SeedAndWait(ctx, "tâche"); ok {
		t.Fatal("expected ok=false on cancel")
	}
}

func TestDriverJournalsParticipants(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		a.feedFrom("hi", "u1")
		journal := filepath.Join(t.TempDir(), "demo.log")
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		d.participants = journal
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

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
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}, {Gateway: rec, Reader: rec}}, toBridge, fromBridge, io.Discard)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.run(ctx)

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
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	a := &fanRecorder{}
	a.feed("q1")
	sock := tmpSock(t)
	acc, err := acceptCtl(sock)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer closeRead(acc)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go RunSession(ctx, sessionTab, "s1", "", []contracts.GatewaySet{{Gateway: a, Reader: a}}, acc, "", nil, nil, sessionSink{}, nil, io.Discard)

	c1 := dialCtl(t, sock)
	gotInput(t, c1, "q1")
	closeRead(c1)

	a.feed("q2")
	c2 := dialCtl(t, sock)
	defer closeRead(c2)
	gotInput(t, c2, "q2")
}

func TestRunSessionReconnectsAfterCompletedTurn(t *testing.T) {
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	a := &fanRecorder{}
	a.feed("q1")
	sock := tmpSock(t)
	acc, err := acceptCtl(sock)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer closeRead(acc)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go RunSession(ctx, sessionTab, "s1", "", []contracts.GatewaySet{{Gateway: a, Reader: a}}, acc, "", nil, nil, sessionSink{}, nil, io.Discard)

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
	closeRead(c1)

	a.feed("q2")
	c2 := dialCtl(t, sock)
	defer closeRead(c2)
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
		logCleanup(c.Scan(func(e contracts.Event) error {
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
	case <-expiresAfter(asyncWaitGuard):
		t.Fatalf("timed out waiting for input %q", want)
	}
}

var errStopScan = stopScanError{}

type stopScanError struct{}

func (stopScanError) Error() string { return "stop" }

func TestFanOutPrefersRoutedEventSink(t *testing.T) {
	rec := &routedRec{}
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: rec}}, nil, nil, io.Discard)
	d.channel = "chan-1"

	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventChunk, Text: "hi"})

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

func TestDriverInvokesCoordinatorOnHandoffTrailer(t *testing.T) {
	from := make(chan contracts.Event, 2)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	rc := &recordingCoord{}
	d.coordinator = rc

	from <- contracts.Event{
		T: eventwire.EventReply, Done: true,
		Text: "fait.\n⟢ handoff: scripter \u2014 finir le module",
	}
	if ok := d.awaitTurn(context.Background(), tokenGuard{}); !ok {
		t.Fatal("awaitTurn should complete on reply{done}")
	}
	if len(rc.reqs) != 1 {
		t.Fatalf("expected 1 handoff, got %d", len(rc.reqs))
	}
	got := rc.reqs[0]
	if got.FromSession != "alpha" || got.ToAgent != "scripter" || got.Task != "finir le module" {
		t.Fatalf("bad handoff request: %+v", got)
	}
}

func TestDriverNoHandoffWithoutTrailer(t *testing.T) {
	from := make(chan contracts.Event, 1)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	rc := &recordingCoord{}
	d.coordinator = rc
	from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "réponse normale"}
	_ = d.awaitTurn(context.Background(), tokenGuard{})
	if len(rc.reqs) != 0 {
		t.Fatalf("no handoff expected, got %d", len(rc.reqs))
	}
}

func TestMaybeCoordinateDispatchesByTrailer(t *testing.T) {
	cases := []struct {
		reply               string
		wantH, wantD, wantR int
	}{
		{"texte\n⟢ handoff: scripter \u2014 tâche", 1, 0, 0},
		{"texte\n⟢ delegate: scripter \u2014 tâche", 0, 1, 0},
		{"texte\n⟢ done: fini, 12 tests verts", 0, 0, 1},
		{"aucun trailer ici", 0, 0, 0},
	}
	for _, tc := range cases {
		from := make(chan contracts.Event, 1)
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "sess", nil, make(chan contracts.Event, 1), from, io.Discard)
		rc := &recordingCoord{}
		d.coordinator = rc
		d.maybeCoordinate(context.Background(), tc.reply)
		if len(rc.reqs) != tc.wantH || len(rc.delegates) != tc.wantD || len(rc.reports) != tc.wantR {
			t.Fatalf("reply %q → handoff=%d delegate=%d report=%d (voulu %d/%d/%d)",
				tc.reply, len(rc.reqs), len(rc.delegates), len(rc.reports), tc.wantH, tc.wantD, tc.wantR)
		}
	}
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

func TestTerminalReplyCarriesAcceptedDelegationBeforeSeedRelease(t *testing.T) {
	from := make(chan contracts.Event, 1)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.agent = "orchestrator"
	d.activeTurnID = "turn-user"
	d.coordinator = &recordingCoord{}
	var emitted []contracts.Event
	replyCh := make(chan string, 1)
	releasedBeforeTerminal := false
	d.emitTap = func(e contracts.Event) {
		if e.T == eventwire.EventReply && e.Done {
			select {
			case <-replyCh:
				releasedBeforeTerminal = true
			default:
			}
		}
		emitted = append(emitted, e)
	}
	d.pendingReply = replyCh

	from <- contracts.Event{
		T: eventwire.EventReply, Done: true,
		Text: "Je délègue.\n⟢ delegate: roblox-scripter \u2014 modifier les nametags",
	}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("turn abandoned")
	}

	last := emitted[len(emitted)-1]
	want := contracts.CoordinationEvent{
		Kind: "delegated", SourceSession: "lead",
		TargetSession: "roblox-scripter-w", Agent: "roblox-scripter",
	}
	if last.Coordination == nil || *last.Coordination != want {
		t.Fatalf("coordination = %+v, want %+v", last.Coordination, want)
	}
	if releasedBeforeTerminal {
		t.Fatal("seed response was released before terminal publication")
	}
	select {
	case <-replyCh:
	default:
		t.Fatal("seed response was not released after coordination")
	}
}

func TestTerminalReplyCarriesCoordinationOutcomesBeforeSeedRelease(t *testing.T) {
	tests := []terminalReplyCase{
		{
			name:        "delegation refusal",
			session:     "lead",
			coordinator: &erroringCoord{err: errors.New("boom")},
			reply:       "Je délègue.\n⟢ delegate: roblox-scripter \u2014 modifier les nametags",
			want: contracts.CoordinationEvent{
				Kind: "delegate_failed", SourceSession: "lead",
				Agent: "roblox-scripter", Summary: "boom",
			},
		},
		{
			name:        "worker report",
			session:     "roblox-scripter-w",
			coordinator: &recordingCoord{},
			reply:       "Terminé.\n⟢ done: nametags corrigés",
			want: contracts.CoordinationEvent{
				Kind: "reported", SourceSession: "roblox-scripter-w",
				ParentSession: "lead", Summary: "nametags corrigés",
			},
		},
		{
			name:        "report refusal",
			session:     "roblox-scripter-w",
			coordinator: &erroringCoord{err: errors.New("  report\n refused\tby lead  ")},
			reply:       "Terminé.\n⟢ done: nametags corrigés",
			want: contracts.CoordinationEvent{
				Kind: "report_failed", SourceSession: "roblox-scripter-w",
				Summary: "report refused by lead",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			runTerminalReplyCase(t, tc)
		})
	}
}

type terminalReplyCase struct {
	name        string
	session     string
	coordinator contracts.Coordinator
	reply       string
	want        contracts.CoordinationEvent
}

type terminalCapture struct {
	replyCh                chan string
	terminal               contracts.Event
	releasedBeforeTerminal bool
}

func (c *terminalCapture) observe(e contracts.Event) {
	if e.T != eventwire.EventReply || !e.Done {
		return
	}
	select {
	case <-c.replyCh:
		c.releasedBeforeTerminal = true
	default:
	}
	c.terminal = e
}

func runTerminalReplyCase(t *testing.T, tc terminalReplyCase) {
	t.Helper()
	from := make(chan contracts.Event, 1)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), tc.session, nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.coordinator = tc.coordinator
	capture := &terminalCapture{replyCh: make(chan string, 1)}
	d.emitTap = capture.observe
	d.pendingReply = capture.replyCh

	from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: tc.reply}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("turn abandoned")
	}

	assertTerminalCoordination(t, capture.terminal, tc.want)
	if capture.releasedBeforeTerminal {
		t.Fatal("seed response was released before terminal publication")
	}
	select {
	case <-capture.replyCh:
	default:
		t.Fatal("seed response was not released after coordination")
	}
}

func assertTerminalCoordination(t *testing.T, terminal contracts.Event, want contracts.CoordinationEvent) {
	t.Helper()
	if terminal.Coordination == nil || *terminal.Coordination != want {
		t.Fatalf("coordination = %+v, want %+v", terminal.Coordination, want)
	}
}

func TestSanitizeCoordinationErrorTruncatesTo160Bytes(t *testing.T) {
	got := sanitizeCoordinationError(errors.New(strings.Repeat("x", 161)))
	want := strings.Repeat("x", 160)
	if got != want {
		t.Fatalf("sanitizeCoordinationError() length = %d, want 160", len(got))
	}
}

func TestSanitizeCoordinationErrorNeverCutsBeforeTheFirstByte(t *testing.T) {
	got := sanitizeCoordinationError(errors.New(strings.Repeat("\x80", 200)))
	if got != "" {
		t.Fatalf("sanitizeCoordinationError() = %q, want empty: no rune start exists to cut on", got)
	}
}

func TestSanitizeCoordinationErrorCutsOnARuneBoundary(t *testing.T) {
	got := sanitizeCoordinationError(errors.New(strings.Repeat("x", 159) + "é" + "y"))
	want := strings.Repeat("x", 159)
	if got != want {
		t.Fatalf("sanitizeCoordinationError() = %q, want %q: a cut inside the accented rune must step back", got, want)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("sanitizeCoordinationError() returned invalid UTF-8 %q", got)
	}
}

func TestCoordinationRefusalStatusUsesStablePublicLabel(t *testing.T) {
	tests := []struct {
		name       string
		reply      string
		wantStatus string
		wantKind   string
	}{
		{
			name:       "delegation",
			reply:      "Je délègue.\n⟢ delegate: scripter \u2014 corriger",
			wantStatus: "delegate refusé",
			wantKind:   "delegate_failed",
		},
		{
			name:       "report",
			reply:      "Terminé.\n⟢ done: corrigé",
			wantStatus: "report refusé",
			wantKind:   "report_failed",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "worker", nil, nil, nil, io.Discard)
			d.operator = fixedLanguageSource(i18n.French)
			d.coordinator = &erroringCoord{
				err: errors.New("sensitive " + strings.Repeat("x", 200)),
			}
			var emitted []contracts.Event
			d.emitTap = func(e contracts.Event) { emitted = append(emitted, e) }

			outcome := d.maybeCoordinate(context.Background(), tc.reply)

			if len(emitted) != 1 || emitted[0].T != eventwire.EventStatus || emitted[0].Text != tc.wantStatus {
				t.Fatalf("public status = %+v, want %q", emitted, tc.wantStatus)
			}
			wantSummary := "sensitive " + strings.Repeat("x", 150)
			if outcome == nil || outcome.Kind != tc.wantKind || outcome.Summary != wantSummary {
				t.Fatalf("typed outcome = %+v, want kind %q and bounded diagnostic", outcome, tc.wantKind)
			}
		})
	}
}

func TestDriverSurfacesCoordinatorErrorAsStatus(t *testing.T) {
	tests := []struct {
		name    string
		trailer string
		want    string
	}{
		{name: "handoff", trailer: "⟢ handoff: scripter \u2014 finir le module", want: "passation refusée : boom"},
		{name: "seal", trailer: "⟢ seal: 4", want: "scellement refusé : boom"},
		{name: "merge", trailer: "⟢ merge: worker-1", want: "fusion refusée : boom"},
		{name: "route", trailer: "⟢ route: relire le module", want: "routage refusé : boom"},
	}
	for index := range tests {
		t.Run(tests[index].name, func(t *testing.T) {
			requireCoordinatorStatus(t, &erroringCoord{err: errors.New("boom")}, i18n.French, tests[index].trailer, tests[index].want)
		})
	}
}

func TestDriverAnnouncesCoordinatorSuccessInSessionLanguage(t *testing.T) {
	tests := []struct {
		name    string
		trailer string
		lang    i18n.Language
		want    string
	}{
		{name: "route in french", trailer: "⟢ route: relire le module", lang: i18n.French, want: "routé vers netter : alpha-netter"},
		{name: "route in english", trailer: "⟢ route: relire le module", lang: i18n.English, want: "routed to netter: alpha-netter"},
		{name: "seal in french", trailer: "⟢ seal: 4", lang: i18n.French, want: "cohorte scellée à 4"},
		{name: "seal in english", trailer: "⟢ seal: 4", lang: i18n.English, want: "cohort sealed at 4"},
		{name: "merge in french", trailer: "⟢ merge: worker-1", lang: i18n.French, want: "fusion traitée pour lead"},
		{name: "merge in english", trailer: "⟢ merge: worker-1", lang: i18n.English, want: "merge handled for lead"},
	}
	for index := range tests {
		t.Run(tests[index].name, func(t *testing.T) {
			requireCoordinatorStatus(t, &recordingCoord{}, tests[index].lang, tests[index].trailer, tests[index].want)
		})
	}
}

func TestDriverAnnouncesLaunchedCohortWithEachWorkerName(t *testing.T) {
	tests := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "in french", lang: i18n.French, want: "cohorte lancée : 2 workers (scripter-w1, scripter-w2)"},
		{name: "in english", lang: i18n.English, want: "cohort launched: 2 workers (scripter-w1, scripter-w2)"},
	}
	for index := range tests {
		t.Run(tests[index].name, func(t *testing.T) {
			requireCoordinatorStatus(t, &distinctWorkersCoord{}, tests[index].lang, "⟢ fanout: scripter \u2014 a ;; b", tests[index].want)
		})
	}
}

type distinctWorkersCoord struct {
	recordingCoord
}

func (r *distinctWorkersCoord) FanOut(_ context.Context, req contracts.FanOutRequest) ([]string, error) {
	r.fanouts = append(r.fanouts, req)
	spawned := make([]string, len(req.Tasks))
	for i := range req.Tasks {
		spawned[i] = req.ToAgent + "-w" + strconv.Itoa(i+1)
	}
	return spawned, nil
}

func requireCoordinatorStatus(t *testing.T, coord contracts.Coordinator, lang i18n.Language, trailer, want string) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		rec := &sinkRecorder{}
		from := make(chan contracts.Event, 2)
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: rec}}, make(chan contracts.Event, 1), from, io.Discard)

		lifetime, stopLifetime := context.WithCancel(context.Background())
		defer stopLifetime()
		mustStartDemux(lifetime, t, d)

		d.coordinator = coord
		d.operator = fixedLanguageSource(lang)

		from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "fait.\n" + trailer}
		if ok := d.awaitTurn(context.Background(), tokenGuard{}); !ok {
			t.Fatal("awaitTurn should complete on reply{done}")
		}

		requireSettled(t, func() bool {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			for index := range rec.emitted {
				if rec.emitted[index].T == eventwire.EventStatus && rec.emitted[index].Text == want {
					return true
				}
			}
			return false
		}, "status event carrying the coordinator's refusal fanned out")
	})
}

func TestDriverInvokesCoordinatorOnSealTrailer(t *testing.T) {
	from := make(chan contracts.Event, 2)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	rc := &recordingCoord{}
	d.coordinator = rc

	from <- contracts.Event{T: eventwire.EventReply, Done: true, Text: "cohorte lancée.\n⟢ seal: 4"}
	if ok := d.awaitTurn(context.Background(), tokenGuard{}); !ok {
		t.Fatal("awaitTurn should complete on reply{done}")
	}
	if len(rc.seals) != 1 {
		t.Fatalf("expected 1 seal, got %d", len(rc.seals))
	}
	if rc.seals[0].FromSession != "lead" || rc.seals[0].Expected != 4 {
		t.Fatalf("bad seal request: %+v", rc.seals[0])
	}
}

func TestDriverInvokesCoordinatorOnFanOutTrailer(t *testing.T) {
	from := make(chan contracts.Event, 2)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	rc := &recordingCoord{}
	d.coordinator = rc

	from <- contracts.Event{
		T: eventwire.EventReply, Done: true,
		Text: "je lance.\n⟢ fanout: scripter \u2014 a ;; b",
	}
	if ok := d.awaitTurn(context.Background(), tokenGuard{}); !ok {
		t.Fatal("awaitTurn should complete on reply{done}")
	}
	if len(rc.fanouts) != 1 {
		t.Fatalf("expected 1 fanout, got %d", len(rc.fanouts))
	}
	got := rc.fanouts[0]
	if got.FromSession != "lead" || got.ToAgent != "scripter" || len(got.Tasks) != 2 ||
		got.Tasks[0] != "a" || got.Tasks[1] != "b" {
		t.Fatalf("bad fanout request: %+v", got)
	}
}

func TestDriverInvokesCoordinatorOnRouteTrailer(t *testing.T) {
	rc := &recordingCoord{}
	d := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: rc}
	d.maybeCoordinate(context.Background(), "voici mon plan\n⟢ route: un module réseau")
	if len(rc.routes) != 1 {
		t.Fatalf("Route calls = %d, want 1", len(rc.routes))
	}
	if rc.routes[0].FromSession != "lead" || rc.routes[0].Task != "un module réseau" {
		t.Fatalf("Route req = %+v", rc.routes[0])
	}
}

func TestSubmitEnqueuesAnInputFrame(t *testing.T) {
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessionTab.register("s1", d)
	defer sessionTab.unregister("s1", d)

	if !sessionTab.Submit(t.Context(), "s1", contracts.Inbound{Author: "leo", Text: "fix the login bug"}) {
		t.Fatal("Submit reported no live session for a registered driver")
	}
	select {
	case q := <-d.queue:
		if q.ev.T != eventwire.EventInput || q.ev.Who != "leo" || q.ev.Text != "fix the login bug" {
			t.Fatalf("queued %+v, want an input frame from leo", q.ev)
		}
	default:
		t.Fatal("Submit queued nothing")
	}
}

func TestSubmitOnUnknownSessionReportsFalse(t *testing.T) {
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	if sessionTab.Submit(t.Context(), "nobody-home", contracts.Inbound{Text: "hi"}) {
		t.Fatal("Submit reported success for an unregistered session")
	}
}

func TestSubmitJournalsTheAuthor(t *testing.T) {
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	dir := t.TempDir()
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s2", nil, nil, nil, io.Discard)
	d.participants = filepath.Join(dir, "participants")
	sessionTab.register("s2", d)
	defer sessionTab.unregister("s2", d)

	sessionTab.Submit(t.Context(), "s2", contracts.Inbound{Author: "leo", AuthorID: "42", Text: "hi"})
	<-d.queue
	b, err := os.ReadFile(d.participants)
	if err != nil || !strings.Contains(string(b), "42") {
		t.Fatalf("author id not journalled: %q err=%v", b, err)
	}
}
