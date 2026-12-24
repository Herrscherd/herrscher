package host

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func remoteFollowFixture(t *testing.T) (*state.State, *sessionTable) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: followProbeKind, Category: contracts.CategoryGateway}})
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.gateways = []Deps{{Gateway: kindedGateway{kind: followProbeKind}}, kindedDep("chat")}
	table.salons = &fakeSalons{}
	table.register("alpha", newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil))
	return st, table
}

func TestFollowUnfollowAndAdoptWorkOnASessionPlacedOnARemoteHost(t *testing.T) {
	st, table := remoteFollowFixture(t)
	ctx := context.Background()
	follow := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	unfollow := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	adopt := sessionLeafFor("adopt-salon", sessionAdoptSalonVerb(testSessionLeafNames(), st, table))
	if _, err := follow.Run(ctx, followArgs(nil)); err != nil {
		t.Fatalf("follow on a remote session: %v", err)
	}
	if sess := sessionOf(t, st); !slices.Contains(sess.Gateways, followProbeKind) {
		t.Fatalf("follow left gateways %v on the remote session", sess.Gateways)
	}
	if _, err := unfollow.Run(ctx, followArgs(nil)); err != nil {
		t.Fatalf("unfollow on a remote session: %v", err)
	}
	if _, err := adopt.Run(ctx, adoptArgs("REMOTE-SALON")); err != nil {
		t.Fatalf("adopt-salon on a remote session: %v", err)
	}
	if sess := sessionOf(t, st); !slices.Contains(sess.AdoptedSalons, followProbeKind) || sess.Salons[followProbeKind] != "REMOTE-SALON" {
		t.Fatalf("adopt on a remote session left salons %v, adopted %v", sess.Salons, sess.AdoptedSalons)
	}
}
