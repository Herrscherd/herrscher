package issuewebhook

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestNewHandlerRefusesARouteTheHostAlreadyServes(t *testing.T) {
	webhook := testWebhook()
	webhook.Route = "/health"
	_, err := NewHandler(webhook, Config{}, nil, nil, time.Now)
	if !errors.Is(err, ErrReservedRoute) {
		t.Fatalf("NewHandler on /health = %v, want ErrReservedRoute", err)
	}
}

func TestNewHandlerRefusesARouteThatIsNotAPlainPath(t *testing.T) {
	for _, route := range []string{"webhooks/github", "/x{", "/a/../b"} {
		webhook := testWebhook()
		webhook.Route = route
		_, err := NewHandler(webhook, Config{}, nil, nil, time.Now)
		if !errors.Is(err, contracts.ErrInvalidIssueWebhook) {
			t.Fatalf("NewHandler on %q = %v, want ErrInvalidIssueWebhook", route, err)
		}
	}
}
