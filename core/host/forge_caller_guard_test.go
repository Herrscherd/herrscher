package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func asPrincipal(ctx context.Context, principal authz.Principal) context.Context {
	return context.WithValue(ctx, corePrincipalKey{}, principal)
}

func TestAViewerGetsNoTokenForACoveredRepository(t *testing.T) {
	for _, verb := range []string{verbPRStatus, verbPRChecks, verbPRComments} {
		t.Run(verb, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
				t.Fatal(err)
			}
			opened := 0
			reg := newPRRegistryWithGate(t, st, coveringGate(t, prFixtureRepository), countingOpener(&fakePRForge{pullRequest: prNumbered(t)}, &opened))
			ctx := asPrincipal(t.Context(), authz.DevicePrincipal("viewer"))

			if _, err := reg.Dispatch(ctx, []string{nsSession, verbPR, verb, "--name", "alpha"}); err != nil {
				t.Logf("%s for the viewer: %v", verb, err)
			}
			if opened != 0 {
				t.Fatalf("%s opened the forge %d times for a viewer, want 0: a viewer got a token the operator bypass handed it", verb, opened)
			}
		})
	}
}

func TestAMemberCannotCloneARepositoryHeHoldsNoAccessTo(t *testing.T) {
	registerOnlyForgePlugin(t, githubPlugin(nil))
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
	cloner := forgeCloner{forges: &connectorHost{families: map[string]*connectorVerbs{
		forgeport.KindGitHub: {service: service, store: st},
	}}, clone: func(context.Context, contracts.ForgeCredentials, string, string) (string, error) {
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
