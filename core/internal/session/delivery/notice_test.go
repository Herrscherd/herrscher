package delivery

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestNoticeIsDeliveredWhenTheParentContextIsCancelledDuringANotify(t *testing.T) {
	gateway := newNoticeGateway()
	gateway.entered = make(chan struct{}, 1)
	gateway.release = make(chan struct{})
	driver := deliveryTo(plugin.GatewaySet{Gateway: gateway})
	parent, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	driver.Start(parent)
	driver.Notify(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	select {
	case <-gateway.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("gateway never started the notice")
	}
	cancel()
	close(gateway.release)
	if got := awaitNotice(t, gateway); got.notice.Code != contracts.CodeCompacted {
		t.Fatalf("notice = %+v, want compaction.done after the parent was cancelled", got.notice)
	}
}

func TestNoticesReachTheGatewayInTheOrderTheyWereRaised(t *testing.T) {
	gateway := newNoticeGateway()
	driver := deliveryTo(plugin.GatewaySet{Gateway: gateway})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	driver.Start(ctx)
	codes := []contracts.Code{contracts.CodeCompacted, contracts.CodeCompactUnavailable, contracts.Code(99)}
	for _, code := range codes {
		driver.Notify(t.Context(), contracts.Notice{Code: code}, nil)
	}
	for _, code := range codes {
		if got := awaitNotice(t, gateway); got.notice.Code != code {
			t.Fatalf("notice = %d, want %driver in raising order", got.notice.Code, code)
		}
	}
}

func TestANoticeInFlightIsNotSentToAReleasedGateway(t *testing.T) {
	gateway := newNoticeGateway()
	gateway.kind = "departed"
	driver := deliveryTo()
	unfollow(driver, gateway)

	driver.deliverNotice(context.Background(), noticeDelivery{sink: gateway, conv: contracts.Conversation{Gateway: "departed", ID: "S"}, lang: inFrench, notice: contracts.Notice{Code: contracts.CodeCompacted}})
	if sent := len(gateway.delivered); sent != 0 {
		t.Fatalf("a notice in flight reached a released gateway %d times, want 0", sent)
	}
}
