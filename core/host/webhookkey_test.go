package host

import "testing"

const testWebhookSecret = "0123456789abcdef-test"

func resetWebhookCapture(t *testing.T) {
	t.Helper()
	reset := func() {
		capturedWebhook.mu.Lock()
		defer capturedWebhook.mu.Unlock()
		capturedWebhook.secret = ""
		capturedWebhook.captured = false
	}
	reset()
	t.Cleanup(reset)
}

func TestStartupCapturesTheWebhookSecretOutOfTheEnvironment(t *testing.T) {
	resetAnnounceCapture(t)
	resetGatewayCapture(t)
	resetWebhookCapture(t)
	env := map[string]string{envWebhookSecret: testWebhookSecret}
	err := captureStartupSecrets(
		func() error { return nil },
		func() {},
		func(k string) string { return env[k] },
		func(k string) error { delete(env, k); return nil },
	)
	if err != nil {
		t.Fatalf("startup: %v", err)
	}
	if _, still := env[envWebhookSecret]; still {
		t.Fatal("the webhook secret must leave the process environment at startup")
	}
	if got := webhookSecret(); got != testWebhookSecret {
		t.Fatalf("the webhook secret must stay captured for the listener, got %q", got)
	}
}
