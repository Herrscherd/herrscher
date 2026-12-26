package host

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/fleet/fleetcmd"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func hostOptions(layout RuntimeLayout, operator i18n.Language) Options {
	return Options{Runtime: layout, Warnings: io.Discard, sshVersion: runner.NewSSHVersion(), live: newOperatorLanguage(operator)}
}

func testHostDialer(layout RuntimeLayout) fleet.Dialer {
	return hostDialer(clitext.NewMessages(), testLanguage(), io.Discard, layout, runner.NewSSHVersion())
}

func hostRegistryAt(t *testing.T, st *state.State, layout RuntimeLayout) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	options := hostOptions(layout, i18n.English)
	if err := mountHosts(reg, clitext.NewMessages(), options, newHostDesk(clitext.NewMessages(), options, st)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runHostVerb(t *testing.T, reg *cli.Registry, verb string, args map[string]string) (string, error) {
	t.Helper()
	return plain(reg.Run(t.Context(), []string{fleetcmd.FamilyName, verb}, contracts.Input{Args: args}))
}

func writeStateConfig(t *testing.T, body string) {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheDiscoveryProbesTheConfiguredTailnetPort(t *testing.T) {
	for body, want := range map[string]int{`{"deviceTailscale":{"port":7443}}`: 7443, `{}`: 0} {
		writeStateConfig(t, body)
		port, err := configuredTailnetPort(clitext.NewMessages())
		if err != nil || port != want {
			t.Fatalf("config %s gave port %d and %v, want %d", body, port, err, want)
		}
	}
}

func TestAMalformedConfigNamesNoTailnetPort(t *testing.T) {
	writeStateConfig(t, `{"deviceTailscale":`)
	if _, err := configuredTailnetPort(clitext.NewMessages()); err == nil {
		t.Fatal("a malformed config.json was read as no port")
	}
}
