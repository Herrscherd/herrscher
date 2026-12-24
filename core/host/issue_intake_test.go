package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
)

func TestWebhookConfigIsValidatedBeforeTheStateAndThePluginsStart(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "127.0.0.1:8787")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	options := Options{
		Runtime:          testRuntime(t),
		StatePath:        statePath,
		RemoteCategories: categorySet(contracts.CategoryGateway),
		Warnings:         &warnings,
	}
	err := serveHub(context.Background(), clitext.NewMessages(), nil, nil, options, time.Now, time.Second)
	if !errors.Is(err, issuewebhook.ErrSecretMissing) {
		t.Fatalf("error = %v, want ErrSecretMissing before the state is loaded", err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("a remote plugin category was processed before the refusal: %q", warnings.String())
	}
}

func TestRemoteCategoryWarningReachesTheWarningsWriter(t *testing.T) {
	var warnings bytes.Buffer
	startRemotePluginHosts(context.Background(), "unused", categorySet(contracts.CategoryGateway), operatorLogger(&warnings))
	if !strings.Contains(warnings.String(), "remote category not yet supported") {
		t.Fatalf("control failed: the warning did not reach the writer: %q", warnings.String())
	}
}

func TestWebhookIsOffByDefault(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	cfg, err := issueWebhookSettings(clitext.NewMessages())
	if err != nil || cfg.Enabled() {
		t.Fatalf("settings = enabled %v, err %v; want disabled", cfg.Enabled(), err)
	}
}

func TestWebhookStartupRefusesAnAddressWithoutSecret(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "127.0.0.1:8787")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	_, err := issueWebhookSettings(clitext.NewMessages())
	if !errors.Is(err, issuewebhook.ErrSecretMissing) {
		t.Fatalf("error = %v, want ErrSecretMissing", err)
	}
}
