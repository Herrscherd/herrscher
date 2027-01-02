package host

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const renameBoxFamily = "notes"

func renameConnectorsDesk(t *testing.T, configBody string) (*cli.Registry, *state.State, string, string) {
	t.Helper()
	useVaultState(t)
	partDir := t.TempDir()
	store := state.NewState(filepath.Join(partDir, "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Agent: "rin"}, nil); err != nil {
		t.Fatal(err)
	}
	agents := agent.NewStore(t.TempDir())
	if _, err := agents.Create(agent.CreateSpec{Name: "rin", Soul: "soul"}); err != nil {
		t.Fatal(err)
	}
	if err := connectors.Open(partDir, renameBoxFamily).Add(context.Background(), connectors.Instance{
		Name:    "box",
		Kind:    "imap",
		Default: connectors.AccessNone,
		Agents:  map[string]connectors.Access{"rin": connectors.AccessRead},
	}, nil, ""); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(partDir, "config.json")
	if err := os.WriteFile(configPath, []byte(configBody), 0o600); err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	registry := cli.NewRegistry(messages)
	voices := agent.NewDirectory(agents, nil, slog.New(slog.DiscardHandler), nil)
	host := agentHost{
		messages:   messages,
		lang:       fixedLanguageSource(i18n.English),
		warnings:   io.Discard,
		store:      store,
		agents:     agents,
		voices:     voices,
		partDir:    partDir,
		configPath: configPath,
		families:   func() []string { return []string{renameBoxFamily} },
	}
	if err := mountAgents(context.Background(), registry, host); err != nil {
		t.Fatal(err)
	}
	return registry, store, partDir, configPath
}

const renameTriggersConfig = `{"issueTriggers": {
  "forge.example.test/o/a": {"labels": ["bug"], "agent": "Rin"},
  "forge.example.test/o/b": {"labels": ["bug"], "agent": "other"}
}}`

func TestAgentRenameFollowsTheConnectorAccessAndNamesTheStaleTriggers(t *testing.T) {
	registry, _, partDir, _ := renameConnectorsDesk(t, renameTriggersConfig)

	result, err := registry.Dispatch(WithLocalOperator(context.Background()), []string{"agent", "rename", "--name=rin", "--new-name=ren", "--json"})
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	text, err := cli.Render(clitext.NewMessages(), result, nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "forge.example.test/o/a") || strings.Contains(text, "forge.example.test/o/b") {
		t.Fatalf("reply = %s, want only the repository whose trigger names rin", text)
	}

	box, err := connectors.Open(partDir, renameBoxFamily).Find("box")
	if err != nil {
		t.Fatal(err)
	}
	if box.AccessOf("ren") != connectors.AccessRead {
		t.Fatalf("ren holds %v on box, want the read access rin held", box.AccessOf("ren"))
	}
	if _, kept := box.Agents["rin"]; kept {
		t.Fatal("the old name must leave the connector table")
	}
}

func TestAgentRenameRefusedWhenAConnectorCatalogueCannotBeRead(t *testing.T) {
	registry, store, partDir, _ := renameConnectorsDesk(t, renameTriggersConfig)
	if err := os.WriteFile(filepath.Join(connectors.DirOf(partDir, renameBoxFamily), renameBoxFamily+"s.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := registry.Dispatch(WithLocalOperator(context.Background()), []string{"agent", "rename", "--name=rin", "--new-name=ren"}); err == nil {
		t.Fatal("rename must fail when a connector catalogue cannot be read")
	}
	if _, found := store.FindSession("alpha"); !found {
		t.Fatal("the session must keep its state")
	}
	if session, _ := store.FindSession("alpha"); session.Agent != "rin" {
		t.Fatalf("session runs %q after a refused rename, want rin", session.Agent)
	}
}

func TestAgentRenameSucceedsAndNamesNothingWhenTheConfigIsUnreadable(t *testing.T) {
	registry, _, partDir, _ := renameConnectorsDesk(t, "{")

	result, err := registry.Dispatch(WithLocalOperator(context.Background()), []string{"agent", "rename", "--name=rin", "--new-name=ren", "--json"})
	if err != nil {
		t.Fatalf("rename must succeed when the config is unreadable: %v", err)
	}
	text, err := cli.Render(clitext.NewMessages(), result, nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "stale_triggers") {
		t.Fatalf("reply = %s, want no trigger named from an unreadable config", text)
	}
	box, err := connectors.Open(partDir, renameBoxFamily).Find("box")
	if err != nil {
		t.Fatal(err)
	}
	if box.AccessOf("ren") != connectors.AccessRead {
		t.Fatalf("ren holds %v on box, want the read access rin held", box.AccessOf("ren"))
	}
}

func TestTheCommandTreeGivesAgentRenameTheInstalledFamilies(t *testing.T) {
	useVaultState(t)
	registry, engines := operatorRegistryWithConnectors(t, []*connector.Connector{connectorstest.New(t, "alpha").Connector()})
	if _, err := engines.agents.Create(agent.CreateSpec{Name: "rin", Soul: "soul"}); err != nil {
		t.Fatal(err)
	}
	families := engines.connectors.families.Names()
	if len(families) == 0 {
		t.Fatal("the registry hosts no connector")
	}
	catalog := connectors.Open(engines.partDir, families[0])
	if err := catalog.Add(t.Context(), connectors.Instance{
		Name:    "box",
		Kind:    "imap",
		Default: connectors.AccessNone,
		Agents:  map[string]connectors.Access{"rin": connectors.AccessRead},
	}, nil, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := registry.Dispatch(WithLocalOperator(t.Context()), []string{"agent", "rename", "--name=rin", "--new-name=ren"}); err != nil {
		t.Fatal(err)
	}

	box, err := catalog.Find("box")
	if err != nil {
		t.Fatal(err)
	}
	if box.AccessOf("ren") != connectors.AccessRead {
		t.Fatalf("ren holds %v on box, want the read access rin held", box.AccessOf("ren"))
	}
}
