package host

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"context"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestABackendNoticeIsDeliveredToTheNoticeSink(t *testing.T) {
	gateway := newNoticeGateway()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: gateway})})
	d.Delivery.Start(ctx)
	d.Voice.NotifyFromAgent(ctx, contracts.Event{T: contracts.EventBackendNotice, Value: strconv.FormatUint(uint64(contracts.CodeResumeLost), 10)})
	record := awaitNotice(t, gateway)
	if record.notice.Code != contracts.CodeResumeLost {
		t.Fatalf("delivered code = %v, want CodeResumeLost", record.notice.Code)
	}
}

func TestABackendNoticeReachesTheAttachedTabs(t *testing.T) {
	gateway := newNoticeGateway()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var tapped []contracts.Event
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: gateway}),
		publish:   func(event contracts.Event) { tapped = append(tapped, event) },
	})
	d.Delivery.Start(ctx)
	wantCode := strconv.FormatUint(uint64(contracts.CodeResumeLost), 10)
	d.Voice.NotifyFromAgent(ctx, contracts.Event{T: contracts.EventBackendNotice, Value: wantCode})
	if len(tapped) != 1 || tapped[0].Body.Type() != contracts.EventBackendNotice || tapped[0].Value != wantCode || eventview.Of(tapped[0]).Text != "" {
		t.Fatalf("attached tabs got %+v, want one backend_notice event carrying code %s and no text", tapped, wantCode)
	}
	awaitNotice(t, gateway)
}

func TestABackendNoticeFailureRelaysNoCompactionFailure(t *testing.T) {
	gateway := newFailingNoticeGateway()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: gateway})})
	d.Delivery.Start(ctx)
	d.Voice.NotifyFromAgent(t.Context(), contracts.Event{T: contracts.EventBackendNotice, Value: strconv.FormatUint(uint64(contracts.CodeResumeLost), 10)})
	awaitCall(t, gateway.calls)
	drainNotices(t, d)
	select {
	case relay := <-d.Delivery.Relays():
		t.Fatalf("backend notice relayed %+v", relay)
	default:
	}
}

type postRecorder struct {
	fakeGateway

	posts chan string
}

func (g *postRecorder) Post(_ context.Context, _ contracts.Conversation, text string) (contracts.MessageID, error) {
	g.posts <- text
	return "", nil
}

func TestABackendNoticeSkipsAGatewayWithoutNoticeSink(t *testing.T) {
	gateway := &postRecorder{posts: make(chan string, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: gateway})})
	d.Voice.NotifyFromAgent(ctx, contracts.Event{T: contracts.EventBackendNotice, Value: strconv.FormatUint(uint64(contracts.CodeResumeLost), 10)})
	d.Delivery.Start(ctx)
	drainNotices(t, d)
	select {
	case text := <-gateway.posts:
		t.Fatalf("gateway without NoticeSink received %q", text)
	default:
	}
}
