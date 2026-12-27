package manage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/internal/errwriter"
)

func inputWith(rest []string, pairs ...string) contracts.Input {
	args := make(map[string]string, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		args[pairs[i]] = pairs[i+1]
	}
	return contracts.Input{Args: args, Rest: rest}
}

func runPluginHost(t *testing.T, sub string, input contracts.Input) (int, string, string) {
	t.Helper()
	var out, errOut strings.Builder
	code := pluginHost(context.Background(), testMessages(), errwriter.New(&out), errwriter.New(&errOut), sub, input)
	return code, out.String(), errOut.String()
}

func TestPluginRmIsAnAutonomousAliasOfRemove(t *testing.T) {
	const module = "example.test/acme/beta"
	dir := hostDir(t, module, "example.test/acme/keep")

	code, _, errText := runPluginHost(t, verbRemove, inputWith([]string{module}, terminalcmd.HostFlagParam, dir, terminalcmd.NoBuildParam, "true"))
	if code != 0 {
		t.Fatalf("plugin rm exited %d, want 0; stderr: %s", code, errText)
	}
	src, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), module) {
		t.Fatalf("plugin rm left %s in plugins.go", module)
	}
	if !strings.Contains(string(src), "example.test/acme/keep") {
		t.Fatal("plugin rm removed a module it was not asked to remove")
	}
}

func TestPluginListWithoutAHostShowsTheCatalog(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Chdir(t.TempDir())

	code, out, errText := runPluginHost(t, verbList, contracts.Input{})
	if code != 0 {
		t.Fatalf("plugin list without a host exited %d, want 0; stderr: %s", code, errText)
	}
	const entry = "gateway/console  github.com/Herrscherd/herrscher/plugins/console"
	if !strings.Contains(out, entry) {
		t.Fatalf("plugin list without a host printed %q, want the catalog entry %q", out, entry)
	}
}
