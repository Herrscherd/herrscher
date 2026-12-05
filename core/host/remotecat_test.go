package host

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestSupportedRemoteCategoriesAreMemoryOrchestratorBackend(t *testing.T) {
	for _, c := range []contracts.Category{
		contracts.CategoryMemory, contracts.CategoryOrchestrator, contracts.CategoryBackend,
	} {
		if !SupportedRemoteCategory(c) {
			t.Fatalf("%q must be a supported remote category (C1/C2/C3)", c)
		}
	}
	if SupportedRemoteCategory(contracts.CategoryGateway) {
		t.Fatal("gateway must not be remote-supported")
	}
	if SupportedRemoteCategory(contracts.CategorySkills) {
		t.Fatal("skills must not be remote-supported")
	}
	if SupportedRemoteCategory(contracts.CategoryCompactor) {
		t.Fatal("compactor must not be remote-supported")
	}
	if SupportedRemoteCategory(contracts.CategoryConnector) {
		t.Fatal("connector must not be remote-supported")
	}
}

func TestStartRemotePluginHostsSkipsConnectorWithWarning(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	startRemotePluginHosts(ctx, "/bin/herrscher",
		categorySet(contracts.CategoryConnector), log)

	out := buf.String()
	if !strings.Contains(out, "not yet supported") || !strings.Contains(out, "category=connector") {
		t.Fatalf("expected an unsupported-category warning for connector, got: %q", out)
	}
}

func TestStartRemotePluginHostsSkipsUnsupportedWithWarning(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	startRemotePluginHosts(ctx, "/bin/herrscher",
		categorySet(contracts.CategoryGateway), log)

	out := buf.String()
	if !strings.Contains(out, "not yet supported") || !strings.Contains(out, "category=gateway") {
		t.Fatalf("expected an unsupported-category warning for gateway, got: %q", out)
	}
}

func TestPluginHostCommandKeepsTheNATSURLOffTheCommandLine(t *testing.T) {
	const url = "tls://operator:hunter2@nats.example:4222"
	t.Setenv("HERRSCHER_NATS", url)
	cmd := pluginHostCommand(context.Background(), "/bin/herrscher", contracts.CategoryMemory)
	for _, arg := range cmd.Args {
		if strings.Contains(arg, "hunter2") || arg == "--nats" {
			t.Fatalf("plugin-host argv %q carries the NATS URL", cmd.Args)
		}
	}
	inherited := false
	for _, pair := range cmd.Env {
		if pair == "HERRSCHER_NATS="+url {
			inherited = true
		}
	}
	if !inherited {
		t.Fatal("plugin-host does not inherit HERRSCHER_NATS")
	}
}
