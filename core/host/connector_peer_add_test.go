package host

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const peerSettingKey = "peers"

func peerDeclaringConnector() *contracts.Connector {
	kinds := []contracts.ConnectorKind{{Name: "plain", Help: "fake.kind.plain", Settings: []contracts.ConnectorSetting{{Key: peerSettingKey, Help: "fake.setting.peers"}}}}
	build := func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (struct{}, error) {
		return struct{}{}, nil
	}
	return contracts.NewConnector("peerhost", kinds, build).WithHooks(contracts.ConnectorHooks{DeclarePeers: declaredPeersOf})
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

func peerAddVerbs(t *testing.T) (*connectorVerbs, context.Context) {
	t.Helper()
	partDir := t.TempDir()
	st, err := state.LoadState(filepath.Join(partDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "worker"}, nil); err != nil {
		t.Fatal(err)
	}
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), st, partDir, &noticeSlot{}, peerDeclaringConnector())
	return verbs, context.WithValue(t.Context(), corePrincipalKey{}, authz.SessionPrincipal("worker"))
}

func TestAddRefusesADeclaredPeerThatTheHostDoesNotHold(t *testing.T) {
	verbs, ctx := peerAddVerbs(t)
	_, err := verbs.add(ctx, contracts.Input{Args: map[string]string{paramName: "bravo", paramConnectorKind: "plain", peerSettingKey: "charlie"}})
	if !errors.Is(err, contracts.ErrPeerAbsent) {
		t.Fatalf("add with an absent declared peer: %v, want ErrPeerAbsent", err)
	}
}

func TestAddWithoutDeclaredPeersIsNotRefusedForThem(t *testing.T) {
	verbs, ctx := peerAddVerbs(t)
	_, err := verbs.add(ctx, contracts.Input{Args: map[string]string{paramName: "bravo", paramConnectorKind: "plain"}})
	if errors.Is(err, contracts.ErrPeerAbsent) {
		t.Fatalf("add without declared peers refused for an absent peer: %v", err)
	}
}
