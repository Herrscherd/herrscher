package host

import (
	"context"
	"strings"
	"testing"
)

func TestPluginHostCommandKeepsTheNATSURLOffTheCommandLine(t *testing.T) {
	const url = "tls://operator:hunter2@nats.example:4222"
	t.Setenv("HERRSCHER_NATS", url)
	cmd := pluginHostCommand(context.Background(), "/bin/herrscher")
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
