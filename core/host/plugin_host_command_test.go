package host

import (
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func daemonPluginHost(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd, err := pluginHostCommand(t.Context(), "/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestTheDaemonHoldsTheInputThatEndsItsPluginHost(t *testing.T) {
	cmd := daemonPluginHost(t)
	if !slices.Contains(cmd.Args, "--"+PluginHostStopWithStdinFlag) {
		t.Fatalf("plugin-host argv %q does not tie it to its input", cmd.Args)
	}
	if cmd.Stdin == nil {
		t.Fatal("the plugin-host is given no input to follow")
	}
	t.Cleanup(func() {
		if input, ok := cmd.Stdin.(io.Closer); ok {
			if err := input.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	ended := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, cmd.Stdin)
		ended <- err
	}()
	select {
	case err := <-ended:
		t.Fatalf("the input of the plugin-host ended while the daemon runs: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestPluginHostCommandKeepsTheNATSURLOffTheCommandLine(t *testing.T) {
	const url = "tls://operator:hunter2@nats.example:4222"
	t.Setenv("HERRSCHER_NATS", url)
	cmd := daemonPluginHost(t)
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
