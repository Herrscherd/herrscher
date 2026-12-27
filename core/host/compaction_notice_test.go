package host

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

type noticeRecord struct {
	conv   contracts.Conversation
	lang   i18n.Language
	notice contracts.Notice
}

type noticeGateway struct {
	fakeGateway

	delivered chan noticeRecord
	entered   chan struct{}
	release   chan struct{}
}

func newNoticeGateway() *noticeGateway {
	return &noticeGateway{delivered: make(chan noticeRecord, 8)}
}

func (g *noticeGateway) Notify(ctx context.Context, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if g.entered != nil {
		select {
		case g.entered <- struct{}{}:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if g.release != nil {
		select {
		case <-g.release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	g.delivered <- noticeRecord{conv: conv, lang: lang, notice: notice}
	return "", nil
}

func awaitNotice(t *testing.T, gateway *noticeGateway) noticeRecord {
	t.Helper()
	select {
	case record := <-gateway.delivered:
		return record
	case <-time.After(2 * time.Second):
		t.Fatal("gateway received no notice")
	}
	return noticeRecord{}
}

const barrierPlace = 9

func drainNotices(t *testing.T, d *live.Session) {
	t.Helper()
	barrier := newNoticeGateway()
	if !d.Delivery.Offer(t.Context(), roomAt(barrierPlace, barrier), contracts.Notice{Code: contracts.CodeCompacted}, nil) {
		t.Fatal("the delivery refused the notice that closes the queue")
	}
	awaitNotice(t, barrier)
}

func fillNotices(t *testing.T, d *live.Session, gateway contracts.Gateway) {
	t.Helper()
	taken := true
	for taken {
		taken = d.Delivery.Offer(t.Context(), roomAt(barrierPlace, gateway), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	}
}

func blockNotices(t *testing.T, d *live.Session, gateway *noticeGateway) {
	t.Helper()
	if !d.Delivery.Offer(t.Context(), roomAt(barrierPlace, gateway), contracts.Notice{Code: contracts.CodeCompacted}, nil) {
		t.Fatal("the delivery refused the notice meant to block it")
	}
	select {
	case <-gateway.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("gateway never started the first notice")
	}
	fillNotices(t, d, gateway)
}

func expectNoNotice(t *testing.T, gateway *noticeGateway, d *live.Session) {
	t.Helper()
	drainNotices(t, d)
	select {
	case record := <-gateway.delivered:
		t.Fatalf("gateway received notice %+v, want none", record.notice)
	default:
	}
}

func reasonText(t *testing.T, notice contracts.Notice) string {
	t.Helper()
	reason, ok := notice.Args[0].Value().(string)
	if !ok {
		t.Fatalf("reason argument = %v, want text", notice.Args[0].Value())
	}
	return reason
}

func TestCompactionNoticeReachesTheGatewayTyped(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{
		TokensAfter:    50_000,
		TokensMeasured: true,
		Note:           "compacted",
		Notice:         contracts.Notice{Code: contracts.CodeCompacted},
	})
	if done := waitEmitted(t, f, eventwire.EventCompactionDone); done.Text != "" {
		t.Fatalf("compaction_done text = %q, want none once the notice carries the outcome", done.Text)
	}
	got := awaitNotice(t, gateway)
	if got.notice.Code != contracts.CodeCompacted || len(got.notice.Args) != 0 {
		t.Fatalf("notice = %+v, want compaction.done without arguments", got.notice)
	}
	if got.lang != i18n.French {
		t.Fatalf("notice language = %v, want the session language", got.lang)
	}
	renderer := contracts.NewRenderer()
	inFrench, err := renderer.Render(i18n.French, got.notice)
	if err != nil {
		t.Fatalf("Render fr: %v", err)
	}
	inEnglish, err := renderer.Render(i18n.English, got.notice)
	if err != nil {
		t.Fatalf("Render en: %v", err)
	}
	if inFrench == "" || inEnglish == "" || inFrench == inEnglish {
		t.Fatalf("rendered fr %q and en %q, want two different texts", inFrench, inEnglish)
	}
}

func TestCompactionWithoutNoticeKeepsTheNote(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{TokensAfter: 50_000, TokensMeasured: true, Note: "compacté"})
	if done := waitEmitted(t, f, eventwire.EventCompactionDone); done.Text != "compacté" {
		t.Fatalf("compaction_done text = %q, want the note", done.Text)
	}
}

func TestNoticeWithUnknownCodeFallsBackToTheNote(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
	})
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{
		TokensAfter:    50_000,
		TokensMeasured: true,
		Note:           "compacté",
		Notice:         contracts.Notice{Code: 99},
	})
	if done := waitEmitted(t, f, eventwire.EventCompactionDone); done.Text != "compacté" || done.Tokens != 50_000 {
		t.Fatalf("compaction_done = %+v, want the note and the measured figures", done)
	}
	expectNoNotice(t, gateway, f.driver)
}

func TestBlockedGatewayDoesNotStallTheTurns(t *testing.T) {
	gateway := newNoticeGateway()
	gateway.release = make(chan struct{})
	t.Cleanup(func() { close(gateway.release) })
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{
		TokensAfter:    50_000,
		TokensMeasured: true,
		Note:           "compacted",
		Notice:         contracts.Notice{Code: contracts.CodeCompacted},
	})
	waitEmitted(t, f, eventwire.EventCompactionDone)
	askCompaction(t, f.driver)
	nextFrame(t, f)
}

func TestUnsupportedCompactionFailureTravelsAsANotice(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, "otherkind", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	failed := waitEmitted(t, f, eventwire.EventCompactionFailed)
	got := awaitNotice(t, gateway)
	if got.notice.Code != contracts.CodeCompactUnavailable {
		t.Fatalf("notice = %+v, want compact.unavailable", got.notice)
	}
	requireUnavailable(t, failed)
	if reason := reasonText(t, got.notice); !strings.Contains(reason, `"s1"`) || !strings.Contains(reason, `"otherkind"`) {
		t.Fatalf("reason = %q, want the session and its vendor", reason)
	}
}

func TestSessionLanguageFallsBackToTheOperator(t *testing.T) {
	if got := sessionLanguage(state.Session{Language: "fr"}, i18n.English); got != i18n.French {
		t.Fatalf("sessionLanguage(fr) = %v, want French", got)
	}
	if got := sessionLanguage(state.Session{}, i18n.French); got != i18n.French {
		t.Fatalf("sessionLanguage(empty) = %v, want the operator language", got)
	}
}

func TestGoLiveUsesTheSessionLanguage(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	name := "lang-" + turn.NewID()
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: "incarnation", Language: "en"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	h := newHub(
		store,
		nil,
		nil,
		t.TempDir(),
		nil,
		nil,
		testApprovals(t),
		sessions,
		config.PluginWritesAllow,
	)
	h.runtime = isolatedRuntimeDir(t)
	h.lang = i18n.French
	t.Cleanup(func() { h.goDead(name) })
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	if err := h.goLive(ctx, state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: "incarnation", Language: "en"}); err != nil {
		t.Fatal(err)
	}
	awaitRegisteredIncarnation(t, sessions, name, "incarnation")
	if got := sessions.Lookup(name).Tongue.Language(); got != i18n.English {
		t.Fatalf("driver language = %v, want the session language English over the operator French", got)
	}
}

func openTurnFromElsewhere(t *testing.T, f *compactFixture, tokensIn int) {
	t.Helper()
	mustPush(t, f.driver.Backlog, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Text: "vas-y"}, Origin: contracts.Conversation{Gateway: "elsewhere"}})
	if in := nextFrame(t, f); in.T != eventwire.EventInput {
		t.Fatalf("frame = %+v, want the input turn", in)
	}
	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true, TokensIn: tokensIn}
}

func TestAutomaticCompactionNoticeReachesTheGatewayAfterATurnFromElsewhere(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 50), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	openTurnFromElsewhere(t, f, 150_000)
	if !compactFrameOrQuiet(t, f, mustAnswer(t, contracts.CompactResult{TokensAfter: 20_000, TokensMeasured: true, Note: "compacté", Notice: contracts.Notice{Code: contracts.CodeCompacted}})) {
		t.Fatal("no automatic compaction after a turn from elsewhere")
	}
	if got := awaitNotice(t, gateway); got.notice.Code != contracts.CodeCompacted {
		t.Fatalf("notice = %+v, want compaction.done", got.notice)
	}
}

func TestManualCompactionNoticeReachesTheGatewayAfterATurnFromElsewhere(t *testing.T) {
	gateway := newNoticeGateway()
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	openTurnFromElsewhere(t, f, 10)
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{TokensAfter: 4_000, TokensMeasured: true, Note: "compacté", Notice: contracts.Notice{Code: contracts.CodeCompacted}})
	if got := awaitNotice(t, gateway); got.notice.Code != contracts.CodeCompacted {
		t.Fatalf("notice = %+v, want compaction.done", got.notice)
	}
}

func TestFailurePayloadIsKeptWhenTheFullQueueDropsItsNotice(t *testing.T) {
	gateway := newNoticeGateway()
	gateway.entered = make(chan struct{}, 1)
	gateway.release = make(chan struct{})
	t.Cleanup(func() { close(gateway.release) })
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
		needs.log = slog.New(slog.NewTextHandler(&warntest.Buffer{}, nil))
	})
	blockNotices(t, f.driver, gateway)
	askCompaction(t, f.driver)
	failed := waitEmitted(t, f, eventwire.EventCompactionFailed)
	requireUnavailable(t, failed)
}

func TestFullNoticeQueueDropsTheNoticeAndTheTurnAdvances(t *testing.T) {
	gateway := newNoticeGateway()
	gateway.entered = make(chan struct{}, 1)
	gateway.release = make(chan struct{})
	t.Cleanup(func() { close(gateway.release) })
	logs := &warntest.Buffer{}
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
		needs.log = slog.New(slog.NewTextHandler(logs, nil))
	})
	blockNotices(t, f.driver, gateway)
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{TokensAfter: 4_000, TokensMeasured: true, Note: "compacté", Notice: contracts.Notice{Code: contracts.CodeCompacted}})
	if done := waitEmitted(t, f, eventwire.EventCompactionDone); done.Tokens != 4_000 {
		t.Fatalf("compaction_done = %+v, want the turn to advance past the full queue", done)
	}
	if out := logs.String(); !strings.Contains(out, "dropped") || !strings.Contains(out, "session=s1") || !strings.Contains(out, "code=1") {
		t.Fatalf("log = %q, want the dropped notice with its session and code", out)
	}
}

type failingNoticeGateway struct {
	fakeGateway

	calls  chan struct{}
	events chan contracts.Event
}

func newFailingNoticeGateway() *failingNoticeGateway {
	return &failingNoticeGateway{calls: make(chan struct{}, 1), events: make(chan contracts.Event, 8)}
}

func (g *failingNoticeGateway) Notify(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	g.calls <- struct{}{}
	return "", errors.New("gateway down")
}

func (g *failingNoticeGateway) Emit(event contracts.Event) {
	g.events <- event
}

func awaitCall(t *testing.T, calls chan struct{}) {
	t.Helper()
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("gateway was never asked to deliver the notice")
	}
}

func awaitRelayedCode(t *testing.T, events chan contracts.Event, kind string) contracts.Event {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-events:
			if event.T == kind && relayedCode(t, event) != 0 {
				return event
			}
		case <-deadline:
			t.Fatalf("gateway received no relayed %s carrying a code", kind)
		}
	}
}

func relayedCode(t *testing.T, event contracts.Event) uint16 {
	t.Helper()
	switch event.T {
	case eventwire.EventCompactionDone:
		return codeOf(decodeDone(t, event).Notice)
	case eventwire.EventCompactionFailed:
		return codeOf(decodeFailure(t, event).Notice)
	}
	return 0
}

func codeOf(notice *contracts.Notice) uint16 {
	if notice == nil {
		return 0
	}
	return uint16(notice.Code)
}

func decodeDone(t *testing.T, done contracts.Event) eventwire.CompactionDone {
	t.Helper()
	payload, err := eventwire.DecodeCompactionDone(done.Value)
	if err != nil {
		t.Fatalf("compaction_done value = %q, want a payload: %v", done.Value, err)
	}
	return payload
}

func decodeFailure(t *testing.T, failed contracts.Event) eventwire.CompactionFailure {
	t.Helper()
	payload, err := eventwire.DecodeCompactionFailure(failed.Value)
	if err != nil {
		t.Fatalf("compaction_failed value = %q, want a payload: %v", failed.Value, err)
	}
	return payload
}

func TestNoticeDeliveryFailureRelaysTheSuccessAsDoneNeverAsAFailure(t *testing.T) {
	first := newFailingNoticeGateway()
	second := newFailingNoticeGateway()
	f := newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: first}, contracts.GatewaySet{Gateway: second})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	nextFrame(t, f)
	f.from <- mustAnswer(t, contracts.CompactResult{TokensAfter: 50_000, TokensMeasured: true, Note: "compacted", Notice: contracts.Notice{Code: contracts.CodeCompacted}})
	waitEmitted(t, f, eventwire.EventCompactionDone)
	for _, gateway := range []*failingNoticeGateway{first, second} {
		awaitCall(t, gateway.calls)
		relayed := awaitRelayedCode(t, gateway.events, eventwire.EventCompactionDone)
		if code := codeOf(decodeDone(t, relayed).Notice); code != uint16(contracts.CodeCompacted) || relayed.Text != "" || relayed.Tokens != 50_000 {
			t.Fatalf("relayed = %+v, want compaction_done carrying the compacted code, no text and the measured figures", relayed)
		}
	}
	if n := len(f.emittedOf(eventwire.EventCompactionFailed)); n != 0 {
		t.Fatalf("compaction_failed tapped %d times, want none for a success", n)
	}
}

type postOnlyGateway struct {
	fakeGateway

	posted chan string
}

func (g *postOnlyGateway) Post(_ context.Context, _ contracts.Conversation, text string) (contracts.MessageID, error) {
	g.posted <- text
	return "", nil
}

func awaitPosted(t *testing.T, gateway *postOnlyGateway) string {
	t.Helper()
	select {
	case text := <-gateway.posted:
		return text
	case <-time.After(2 * time.Second):
		t.Fatal("post-only gateway received no text")
	}
	return ""
}

func TestPostOnlyGatewayAndNoticeSinkEachReceiveTheNoticeOnce(t *testing.T) {
	postOnly := &postOnlyGateway{posted: make(chan string, 4)}
	sink := newNoticeGateway()
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: contracts.Degrade(postOnly)}, contracts.GatewaySet{Gateway: sink})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	failed := waitEmitted(t, f, eventwire.EventCompactionFailed)
	requireUnavailable(t, failed)
	got := awaitNotice(t, sink)
	if got.notice.Code != contracts.CodeCompactUnavailable {
		t.Fatalf("notice = %+v, want compact.unavailable", got.notice)
	}
	want, err := contracts.NewRenderer().Render(i18n.French, got.notice)
	if err != nil {
		t.Fatalf("Render fr: %v", err)
	}
	if text := awaitPosted(t, postOnly); text != want {
		t.Fatalf("post-only gateway text = %q, want %q", text, want)
	}
	drainNotices(t, f.driver)
	select {
	case text := <-postOnly.posted:
		t.Fatalf("post-only gateway received a second text %q, want one", text)
	default:
	}
}

func TestRefusedFailureNoticeTapsTheFailureOnce(t *testing.T) {
	gateway := newFailingNoticeGateway()
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	failed := waitEmitted(t, f, eventwire.EventCompactionFailed)
	awaitCall(t, gateway.calls)
	requireUnavailable(t, failed)
	awaitRelayedCode(t, gateway.events, eventwire.EventCompactionFailed)
	if n := len(f.emittedOf(eventwire.EventCompactionFailed)); n != 1 {
		t.Fatalf("compaction_failed tapped %d times, want exactly once", n)
	}
}

func TestRefusedFailureRelayCarriesACodeAndNoText(t *testing.T) {
	gateway := newFailingNoticeGateway()
	f := newConfiguredCompactFixture(t, "cypress", compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.following = followedBy(contracts.GatewaySet{Gateway: gateway})
		needs.operator = fixedLanguageSource(i18n.French)
	})
	askCompaction(t, f.driver)
	waitEmitted(t, f, eventwire.EventCompactionFailed)
	awaitCall(t, gateway.calls)
	relayed := awaitRelayedCode(t, gateway.events, eventwire.EventCompactionFailed)
	payload := decodeFailure(t, relayed)
	if relayed.Text != "" || payload.Notice == nil || payload.Notice.Code != contracts.CodeCompactUnavailable || len(payload.Notice.Args) != 1 {
		t.Fatalf("relayed = %+v, want the compact.unavailable notice with its argument and no text", relayed)
	}
}
