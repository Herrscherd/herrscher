package host

import (
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func gateRegistry(t *testing.T) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind: "banyan", Category: contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool},
		},
	})
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind: "cypress", Category: contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{
				Gate:    contracts.GrainNone,
				GateWhy: "agent exposes no permission hook",
			},
		},
	})
}

func TestABackendIsGatedOnlyWhenItsManifestShowsEveryCall(t *testing.T) {
	gateRegistry(t)
	plugin.Default.Register(plugin.Plugin{Manifest: contracts.Manifest{Kind: "acacia", Category: contracts.CategoryBackend}})

	if why := ungatedBackend("banyan"); why != nil {
		t.Fatalf("banyan shows every call, got %v", why)
	}
	if why := ungatedBackend("cypress"); why == nil || why.Error() != "agent exposes no permission hook" {
		t.Fatalf("cypress must give the reason of its manifest, got %v", why)
	}
	if why := ungatedBackend("acacia"); !errors.Is(why, approval.ErrNoChannel) {
		t.Fatalf("a manifest without a reason = %v, want ErrNoChannel", why)
	}
}

func TestABackendNothingHereNamesIsUngatedWithItsReason(t *testing.T) {
	gateRegistry(t)

	if why := ungatedBackend(""); !errors.Is(why, approval.ErrBackendUnnamed) {
		t.Fatalf("no vendor = %v, want ErrBackendUnnamed", why)
	}
	if unknown, found := errors.AsType[*approval.UnknownBackendError](ungatedBackend("ginkgo")); !found || unknown.Vendor != "ginkgo" {
		t.Fatalf("an unknown vendor = %v, want UnknownBackendError", ungatedBackend("ginkgo"))
	}
}

func TestAFrenchOperatorReadsTheRefusedModeInFrench(t *testing.T) {
	gateRegistry(t)
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(statePath).AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Vendor: "ginkgo"}, nil); err != nil {
		t.Fatalf("add the session: %v", err)
	}
	messages := clitext.NewMessages()
	reg, err := NewRegistry(t.Context(), messages, nil, Options{
		Runtime: testRuntime(t), Instance: instance.Request{Instance: instance.Setting{Value: "inst"}},
		StatePath: statePath, Language: i18n.French,
	})
	if err != nil {
		t.Fatal(err)
	}
	commands := asOperator{disp: reg, lang: fixedLanguage(i18n.French), messages: messages}
	want := "la session s1 ne peut pas tourner en mode plan : ginkgo ne peut pas l'appliquer (aucun fournisseur nommé ginkgo n'est compilé dans ce démon), le mode ne tiendrait pas ; choisis un autre mode"

	for _, command := range [][]string{
		{"session", "set-mode", "--name", "s1", "--mode", "plan"},
		{"approve", "mode", "s1", "plan"},
	} {
		if _, err := commands.Dispatch(t.Context(), command); err == nil || err.Error() != want {
			t.Errorf("%v = %v, want %q", command, err, want)
		}
	}
}
