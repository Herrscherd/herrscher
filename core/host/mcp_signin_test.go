package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	signInTestServer = "agenda"
	signInTestPerson = "alex"
	signInTestURL    = "https://agenda.example/mcp"
)

type recordedSignInNotice struct {
	posted    []string
	told      []string
	withdrawn int
}

func (n *recordedSignInNotice) post(_ context.Context, _, text string) func(context.Context) bool {
	n.posted = append(n.posted, text)
	return func(context.Context) bool {
		n.withdrawn++
		return true
	}
}

func (n *recordedSignInNotice) tell(_ context.Context, _, text string) {
	n.told = append(n.told, text)
}

type signInFixture struct {
	store  *state.State
	waits  *signInWaits
	notice *recordedSignInNotice
	driver *sessionDriver
}

func newSignInFixture(t *testing.T, owner string, wait time.Duration) signInFixture {
	t.Helper()
	store := state.NewState(t.TempDir() + "/state.json")
	if err := store.AddMCPServers([]state.MCPServer{{Name: signInTestServer, Transport: "http", URL: signInTestURL, Status: state.MCPPending, Owner: owner, Cause: mcpregistry.CauseOAuthExpired}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	if err := store.SetMCPDefaultUse(signInTestServer, true); err != nil {
		t.Fatalf("SetMCPDefaultUse: %v", err)
	}
	if err := store.AddSession(state.Session{Name: "alpha", Person: signInTestPerson}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	notice := &recordedSignInNotice{}
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{}, nil, nil, io.Discard)
	driver.signIns = newSignInWaits()
	driver.signInStore = store
	driver.notice = notice
	driver.signInWait = wait
	return signInFixture{store: store, waits: driver.signIns, notice: notice, driver: driver}
}

func runAwaitSignIns(ctx context.Context, driver *sessionDriver) <-chan bool {
	done := make(chan bool, 1)
	go func() { done <- driver.awaitSignIns(ctx) }()
	return done
}

func TestSignInEventNamesTheServerAndCarriesNoSecret(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, 20*time.Millisecond)

	if fixture.driver.awaitSignIns(context.Background()) {
		t.Fatal("the turn resumed although the server is still to sign in")
	}
	if len(fixture.notice.posted) != 1 {
		t.Fatalf("posted %d notices, want 1", len(fixture.notice.posted))
	}
	text := fixture.notice.posted[0]
	if !strings.Contains(text, signInTestServer) || !strings.Contains(text, signInCommand+" "+signInTestServer) {
		t.Fatalf("notice %q does not name the server and the command", text)
	}
	for _, secret := range []string{signInTestURL, "https://", "Bearer", "token"} {
		if strings.Contains(text, secret) {
			t.Fatalf("notice %q leaks %q", text, secret)
		}
	}
	if len(fixture.notice.told) != 1 || fixture.notice.told[0] != text {
		t.Fatalf("gateways were told %q, want the same notice", fixture.notice.told)
	}
}

func TestSignInSuspendsTheTurnUntilTheServerIsSignedIn(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := runAwaitSignIns(ctx, fixture.driver)
	select {
	case resumed := <-done:
		t.Fatalf("the turn returned %v before the server was signed in, want it suspended", resumed)
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	if <-done {
		t.Fatal("the suspended turn reported that it may run")
	}
}

func TestSignInResumesTheTurnOnceTheServerIsConnected(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, time.Minute)

	done := runAwaitSignIns(context.Background(), fixture.driver)
	time.Sleep(20 * time.Millisecond)
	if _, err := fixture.store.UpdateMCPServer(signInTestServer, func(server *state.MCPServer) {
		server.Cause = ""
		server.Status = state.MCPConnected
	}); err != nil {
		t.Fatalf("UpdateMCPServer: %v", err)
	}
	fixture.waits.signalConnected()

	select {
	case resumed := <-done:
		if !resumed {
			t.Fatal("the turn did not resume after the server was connected")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the turn did not resume after the server was connected")
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func TestSignInCancellationEndsTheTurnCleanly(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())

	done := runAwaitSignIns(ctx, fixture.driver)
	time.Sleep(20 * time.Millisecond)
	cancel()

	if <-done {
		t.Fatal("a cancelled turn reported that it may run")
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func TestSignInBoundedDelayEndsTheTurnCleanly(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, 20*time.Millisecond)

	started := time.Now()
	if fixture.driver.awaitSignIns(context.Background()) {
		t.Fatal("a turn still waiting after its delay reported that it may run")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the wait lasted %s, want it bounded by its delay", elapsed)
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func TestSignInIgnoresAnotherPersonsServer(t *testing.T) {
	fixture := newSignInFixture(t, "sam", time.Minute)

	if !fixture.driver.awaitSignIns(context.Background()) {
		t.Fatal("a turn was held for a server that belongs to another person")
	}
	if len(fixture.notice.posted) != 0 {
		t.Fatalf("posted %d notices for another person's server, want none", len(fixture.notice.posted))
	}
}
