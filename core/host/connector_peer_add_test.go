package host

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const peerSettingKey = "peers"

func peerDeclaringConnector() *connector.Connector {
	kinds := []connector.Kind{{Name: "plain", Help: "fake.kind.plain", Settings: []connector.Setting{{Key: peerSettingKey, Help: "fake.setting.peers"}}}}
	build := func(context.Context, connector.Config, connector.Secrets) (struct{}, error) {
		return struct{}{}, nil
	}
	return connector.New("peerhost", kinds, build).WithHooks(connector.Hooks{DeclarePeers: declaredPeersOf})
}

func declaredPeersOf(settings contracts.PluginConfig) ([]contracts.ConnectorName, error) {
	var names []contracts.ConnectorName
	for _, raw := range strings.Split(settings.Settings[peerSettingKey], ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		name, err := contracts.ParseConnectorName(raw)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

func peerAddVerbs(t *testing.T) (commandedConnector, context.Context) {
	t.Helper()
	partDir := t.TempDir()
	st, err := state.LoadState(filepath.Join(partDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "worker"}, nil); err != nil {
		t.Fatal(err)
	}
	family := openConnectorFamily(t, testLanguage(), st, partDir, offlineLine{}, peerDeclaringConnector())
	return family, authz.WithPrincipal(t.Context(), authz.SessionPrincipal("worker"))
}

func TestAddRefusesADeclaredPeerThatTheHostDoesNotHold(t *testing.T) {
	family, ctx := peerAddVerbs(t)
	_, err := family.run(ctx, verbAdd, command.Input{Args: map[string]string{paramName: "bravo", connectorcmd.ParamKind: "plain", peerSettingKey: "charlie"}})
	if !errors.Is(err, connector.ErrPeerAbsent) {
		t.Fatalf("add with an absent declared peer: %v, want ErrPeerAbsent", err)
	}
}

func TestAddWithoutDeclaredPeersIsNotRefusedForThem(t *testing.T) {
	family, ctx := peerAddVerbs(t)
	_, err := family.run(ctx, verbAdd, command.Input{Args: map[string]string{paramName: "bravo", connectorcmd.ParamKind: "plain"}})
	if errors.Is(err, connector.ErrPeerAbsent) {
		t.Fatalf("add without declared peers refused for an absent peer: %v", err)
	}
}
