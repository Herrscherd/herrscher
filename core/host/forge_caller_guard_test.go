package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func asPrincipal(ctx context.Context, principal authz.Principal) context.Context {
	return authz.WithPrincipal(ctx, principal)
}

func TestAViewerGetsNoTokenForACoveredRepository(t *testing.T) {
	for _, verb := range []string{"status", "checks", "comments"} {
		t.Run(verb, func(t *testing.T) {
			st := openPullState(t, sessionforgetest.Clone(t))
			client := openPullForge(t)
			reg := gatedRegistry(t, st, coveringGate(t, prFixtureRepository), client)
			ctx := asPrincipal(t.Context(), authz.DevicePrincipal("viewer"))

			if err := dispatchPR(ctx, t, reg, verb, "--name", "alpha"); err != nil {
				t.Logf("%s for the viewer: %v", verb, err)
			}
			if client.opened != 0 {
				t.Fatalf("%s opened the forge %d times for a viewer, want 0: a viewer got a token the operator bypass handed it", verb, client.opened)
			}
		})
	}
}

func TestAMemberCannotCloneARepositoryHeHoldsNoAccessTo(t *testing.T) {
	registerOnlyForgePlugin(t, testForgePlugin(nil))
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	member := authz.DevicePrincipal("member")
	if _, err = st.SetRole(member.ID, "member", ""); err != nil {
		t.Fatal(err)
	}
	service, ok := coveringGate(t, prFixtureRepository).(connectors.Service)
	if !ok {
		t.Fatal("the covering gate is not a connectors.Service")
	}
	cloned := 0
	cloner := forgeCloner{forges: func() *hosted.Families { return hostOfService(service) }, store: st, clone: func(context.Context, contracts.ForgeCredentials, string, string) (string, error) {
		cloned++
		return "", nil
	}}
	ctx, cancel := context.WithTimeout(asPrincipal(t.Context(), member), 2*time.Second)
	defer cancel()

	_, err = cloner.Clone(ctx, "acme/widget", t.TempDir())
	if cloned != 0 {
		t.Fatalf("Clone for a member with no access reached the cloner %d times, want 0: the guard refuses before any clone", cloned)
	}
	if !errors.Is(err, connectors.ErrUnknownPrincipal) {
		t.Fatalf("Clone for a member with no access = %v, want ErrUnknownPrincipal", err)
	}
}

func TestARepositoryTheForgeCannotReadIsRefusedInTheWordsOfThePlacement(t *testing.T) {
	registerOnlyForgePlugin(t, testForgePlugin(nil))
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	service, ok := coveringGate(t, prFixtureRepository).(connectors.Service)
	if !ok {
		t.Fatal("the covering gate is not a connectors.Service")
	}
	cloner := forgeCloner{forges: func() *hosted.Families { return hostOfService(service) }, store: st, clone: func(context.Context, contracts.ForgeCredentials, string, string) (string, error) {
		return "", forge.ErrRepoSpec
	}}
	if _, err = cloner.Clone(WithLocalOperator(t.Context()), prFixtureRepository, t.TempDir()); !errors.Is(err, workplace.ErrRepositorySpec) {
		t.Fatalf("Clone = %v, want ErrRepositorySpec", err)
	}
}
