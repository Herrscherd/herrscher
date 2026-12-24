package host

import (
	"os"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const envWebhookSecret = "HERRSCHER_WEBHOOK_SECRET"

var capturedWebhook = struct {
	mu       sync.Mutex
	secret   string
	captured bool
}{}

func captureWebhookSecret(getenv func(string) string, unsetenv func(string) error) {
	capturedWebhook.mu.Lock()
	defer capturedWebhook.mu.Unlock()
	if !capturedWebhook.captured {
		capturedWebhook.secret = getenv(envWebhookSecret)
		capturedWebhook.captured = true
	}
	obs.LogCleanup(unsetenv(envWebhookSecret))
}

func webhookSecret() string {
	capturedWebhook.mu.Lock()
	defer capturedWebhook.mu.Unlock()
	if capturedWebhook.captured {
		return capturedWebhook.secret
	}
	return os.Getenv(envWebhookSecret)
}
