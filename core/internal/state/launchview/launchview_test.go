package launchview

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
)

func agentsWithRin(t *testing.T) (*agent.Store, string) {
	t.Helper()
	root := t.TempDir()
	store := agent.NewStore(root)
	if _, err := store.Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	return store, root
}

func TestTheProfileOfAnAgentReachesTheLaunch(t *testing.T) {
	store, _ := agentsWithRin(t)
	for _, err := range []error{
		store.SetModel("rin", "opal-5"),
		store.SetAccount("rin", "perso"),
		store.SetFallbackModel("rin", "cedar", "spruce-1"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	agents := Agents{Store: store, Log: slog.New(slog.DiscardHandler)}

	want := launch.Profile{Vendor: "banyan", Model: "opal-5", Account: "perso", FallbackVendor: "cedar", FallbackModel: "spruce-1"}
	if got, found := agents.Profile("rin"); !found || got != want {
		t.Fatalf("profile = %+v (found %v), want %+v", got, found, want)
	}
	if err := store.SetAccountFallback("rin", agent.SwitchOff); err != nil {
		t.Fatal(err)
	}
	want.KeepsAccount = true
	if got, _ := agents.Profile("rin"); got != want {
		t.Fatalf("profile = %+v, want the account kept: %+v", got, want)
	}
	if got, found := agents.Profile("bob"); found {
		t.Fatalf("an unknown agent has the profile %+v", got)
	}
}

func TestTheDefaultAgentReachesTheLaunchUnlessItCannotBeRead(t *testing.T) {
	store, root := agentsWithRin(t)
	agents := Agents{Store: store, Log: slog.New(slog.DiscardHandler)}
	if err := store.SetDefault("rin"); err != nil {
		t.Fatal(err)
	}
	if got := agents.InUse(); got != "rin" {
		t.Fatalf("default agent = %q, want rin", got)
	}
	if err := os.RemoveAll(filepath.Join(root, "rin")); err != nil {
		t.Fatal(err)
	}
	if got := agents.InUse(); got != "" {
		t.Fatalf("default agent = %q, want none once its home is gone", got)
	}
}
