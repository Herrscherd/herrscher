package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const prFixtureRepository = "acme/widget"

func coveringGate(t *testing.T, folders ...string) repositoryGate {
	t.Helper()
	fake := connectorstest.New(t, sessionforgetest.ForgeKind)
	fake.UseKeyedHost("forge.example.test")
	catalog := connectors.Open(t.TempDir(), sessionforgetest.ForgeKind)
	instance := connectors.Instance{Name: "forge", Kind: connectorstest.KindKeyed, Folders: folders}
	if err := catalog.Add(t.Context(), instance, map[string]string{"secret": "gh-test-token"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return connectors.NewService(catalog, fake.Connector())
}

func TestPRVerbsRefusedWithoutACoveringConnection(t *testing.T) {
	for _, verb := range []string{"status", "show"} {
		t.Run(verb, func(t *testing.T) {
			st := openPullState(t, sessionforgetest.Clone(t))
			client := openPullForge(t)
			reg := gatedRegistry(t, st, closedRepositoryGate{}, client)

			if err := dispatchPR(WithLocalOperator(t.Context()), t, reg, verb, "--name", "alpha"); err == nil {
				t.Fatalf("%s succeeded without a connection covering the repository, want a refusal for the operator too", verb)
			}
			if client.opened != 0 {
				t.Fatalf("forge opened %d times behind a refused repository, want 0", client.opened)
			}
		})
	}
}

func TestPRVerbsRefuseAnotherRepository(t *testing.T) {
	st := openPullState(t, sessionforgetest.Clone(t))
	client := openPullForge(t)
	reg := gatedRegistry(t, st, coveringGate(t, "acme/other"), client)

	if err := dispatchPR(WithLocalOperator(t.Context()), t, reg, "status", "--name", "alpha"); err == nil {
		t.Fatal("status succeeded on a repository no connection covers")
	}
	if client.opened != 0 {
		t.Fatalf("forge opened %d times for a repository no connection covers, want 0", client.opened)
	}
}

func TestPRVerbsMatchTheRepositoryCaseInsensitively(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	gitIn(t.Context(), t, dir, "remote", "set-url", checkout.OriginRemote, "https://forge.example.test/ACME/Widget.git")
	st := openPullState(t, dir)
	client := openPullForge(t)
	reg := gatedRegistry(t, st, coveringGate(t, prFixtureRepository), client)

	if err := dispatchPR(WithLocalOperator(t.Context()), t, reg, "status", "--name", "alpha"); err != nil {
		t.Fatalf("status on ACME/Widget under a connection for acme/widget: %v", err)
	}
	if client.opened != 1 {
		t.Fatalf("forge opened %d times, want 1", client.opened)
	}
}

func TestPRVerbsRefuseAFolderThatEscapesItsRepository(t *testing.T) {
	st := openPullState(t, sessionforgetest.Clone(t))
	client := openPullForge(t)
	reg := gatedRegistry(t, st, coveringGate(t, "acme/widget/../other"), client)

	if err := dispatchPR(WithLocalOperator(t.Context()), t, reg, "status", "--name", "alpha"); err == nil || strings.Contains(err.Error(), "other") {
		t.Fatalf("status with an escaping folder = %v, want a refusal that does not echo the folder", err)
	}
	if client.opened != 0 {
		t.Fatalf("forge opened %d times through an escaping folder, want 0", client.opened)
	}
}
