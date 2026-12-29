package issuewebhook

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/forge"
)

func TestNewHandlerRefusesARouteTheHostAlreadyServes(t *testing.T) {
	webhook := testWebhook()
	webhook.Route = "/health"
	_, err := newHandler(webhook, Config{}, nil, nil, time.Now)
	if !errors.Is(err, ErrReservedRoute) {
		t.Fatalf("NewHandler on /health = %v, want ErrReservedRoute", err)
	}
}

func TestNewHandlerRefusesARouteThatIsNotAPlainPath(t *testing.T) {
	for _, route := range []string{"webhooks/forge", "/x{", "/a/../b"} {
		webhook := testWebhook()
		webhook.Route = route
		_, err := newHandler(webhook, Config{}, nil, nil, time.Now)
		if !errors.Is(err, forge.ErrInvalidIssueWebhook) {
			t.Fatalf("NewHandler on %q = %v, want ErrInvalidIssueWebhook", route, err)
		}
	}
}
