package fleet_test

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	quickPoll = time.Millisecond
	shortWait = 30 * time.Millisecond
	longWait  = 10 * time.Second
	neverWait = time.Hour
)

var errLineRefused = errors.New("line refused")

func placeable(name string) fleet.Host {
	return fleet.Host{Name: name, SSH: "me@" + name, Workspace: hostWorkspace, Bin: hostBin, HostKey: pinnedKey, KnownHosts: "/nowhere", AllProjects: true}
}

func capped(name string, places int) fleet.Host {
	host := placeable(name)
	host.MaxSessions = places
	return host
}

func queued(name string, places int) fleet.Host {
	host := capped(name, places)
	host.WhenFull = fleet.FullWait
	return host
}

func placementOn(store *state.State, adjust func(*fleet.PlacementNeeds)) *fleet.Placement {
	needs := fleet.PlacementNeeds{
		Hosts:     store,
		Connect:   func(host fleet.Host) (runner.SSH, error) { return runner.SSH{Target: host.SSH}, nil },
		Verify:    func(context.Context, runner.SSH, string, string) error { return nil },
		Version:   func() string { return "" },
		LocalCopy: func(repo string) string { return repo },
		WaitLimit: longWait,
		Poll:      quickPoll,
	}
	if adjust != nil {
		adjust(&needs)
	}
	return fleet.NewPlacement(needs)
}

func waitingFor(limit time.Duration) func(*fleet.PlacementNeeds) {
	return func(needs *fleet.PlacementNeeds) { needs.WaitLimit = limit }
}

func verifying(verify func(context.Context, runner.SSH, string, string) error) func(*fleet.PlacementNeeds) {
	return func(needs *fleet.PlacementNeeds) { needs.Verify = verify }
}

func building(version string) func(*fleet.PlacementNeeds) {
	return func(needs *fleet.PlacementNeeds) { needs.Version = func() string { return version } }
}

func placeIn(store *state.State) fleet.Reserve {
	return func(host fleet.Host) error {
		_, err := store.ReserveHostSlot(host.Name, host.MaxSessions)
		return err
	}
}

func occupy(t *testing.T, store *state.State, session, host string) {
	t.Helper()
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: session, Host: host}, nil); err != nil {
		t.Fatal(err)
	}
}

func sshCutOff(ctx context.Context, _ runner.SSH, _, _ string) error {
	return exec.CommandContext(ctx, "sh", "-c", "exit 255").Run()
}

func hangs(ctx context.Context, _ runner.SSH, _, _ string) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestAdmitRefusesAHostThatIsNotRegistered(t *testing.T) {
	store := newStore(t, placeable(hostName))
	err := placementOn(store, nil).Admit(t.Context(), "nowhere", placeIn(store))
	notFound, ok := errors.AsType[*fleet.NotFoundError](err)
	if !ok || notFound.Name != "nowhere" || notFound.Known != hostName {
		t.Fatalf("an unknown host must be refused with the ones that exist, got %v", err)
	}
}

func TestAdmitRefusesAHostWithoutABinary(t *testing.T) {
	bare := placeable(hostName)
	bare.Bin = ""
	store := newStore(t, bare)
	err := placementOn(store, nil).Admit(t.Context(), hostName, placeIn(store))
	if refusal, ok := errors.AsType[*fleet.NotProvisionedError](err); !ok || refusal.Name != hostName {
		t.Fatalf("a host with no binary must be refused as not provisioned, got %v", err)
	}
}

func TestAdmitRefusesAHostItCannotConnectTo(t *testing.T) {
	store := newStore(t, placeable(hostName))
	placement := placementOn(store, func(needs *fleet.PlacementNeeds) {
		needs.Connect = func(fleet.Host) (runner.SSH, error) { return runner.SSH{}, errLineRefused }
	})
	if err := placement.Admit(t.Context(), hostName, placeIn(store)); !errors.Is(err, errLineRefused) {
		t.Fatalf("a refused connection must refuse the session, got %v", err)
	}
}

func TestAdmitRefusesAChangedKeyBeforeAnyCheckOnTheHost(t *testing.T) {
	changed := queued(hostName, 1)
	changed.KeyChanged = otherKey
	store := newStore(t, changed)
	var contacted atomic.Bool
	placement := placementOn(store, verifying(func(context.Context, runner.SSH, string, string) error {
		contacted.Store(true)
		return nil
	}))
	if err := placement.AdmitOrWait(t.Context(), hostName, placeIn(store)); !errors.Is(err, fleet.ErrKeyChanged) {
		t.Fatalf("a host whose key changed must refuse at once, even when it lets sessions wait, got %v", err)
	}
	if contacted.Load() {
		t.Fatal("a host whose key changed must not be contacted")
	}
}

func TestAdmitRefusesAnotherBuildOnlyWhenItsOwnIsKnown(t *testing.T) {
	drifted := placeable(hostName)
	drifted.Version = "v0"
	store := newStore(t, drifted)
	err := placementOn(store, building("v1")).Admit(t.Context(), hostName, placeIn(store))
	refusal, ok := errors.AsType[*fleet.VersionMismatchError](err)
	if !ok || refusal.Have != "v0" || refusal.Want != "v1" {
		t.Fatalf("a host that runs another build must be refused with both builds, got %v", err)
	}
	if err := placementOn(store, nil).Admit(t.Context(), hostName, placeIn(store)); err != nil {
		t.Fatalf("nothing to compare against is not a drift, got %v", err)
	}
}

func TestAdmitTellsAnUnreachableHostFromARefusedBinary(t *testing.T) {
	store := newStore(t, placeable(hostName))
	if err := placementOn(store, verifying(sshCutOff)).Admit(t.Context(), hostName, placeIn(store)); !errors.Is(err, fleet.ErrUnreachable) {
		t.Fatalf("ssh that fails to connect means the host is unreachable, got %v", err)
	}
	refusing := verifying(func(context.Context, runner.SSH, string, string) error { return runner.ErrBinaryChanged })
	err := placementOn(store, refusing).Admit(t.Context(), hostName, placeIn(store))
	if !errors.Is(err, runner.ErrBinaryChanged) || errors.Is(err, fleet.ErrUnreachable) {
		t.Fatalf("a changed binary is not an unreachable host, got %v", err)
	}
}

func TestAdmitFollowsTheCapOfTheHost(t *testing.T) {
	store := newStore(t, capped(hostName, 2))
	occupy(t, store, "run-a", hostName)
	placement := placementOn(store, nil)
	if err := placement.AdmitOrWait(t.Context(), hostName, placeIn(store)); err != nil {
		t.Fatalf("a host below its cap must take a session, got %v", err)
	}
	if err := placement.AdmitOrWait(t.Context(), hostName, placeIn(store)); !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a host at its cap must refuse unless it lets sessions wait, got %v", err)
	}
}

func TestConcurrentAdmissionsTakeOnePlaceEach(t *testing.T) {
	const racers = 20
	store := newStore(t, capped(hostName, 1))
	placement := placementOn(store, nil)
	var admitted atomic.Int32
	var racing sync.WaitGroup
	for range racers {
		racing.Go(func() {
			err := placement.Admit(t.Context(), hostName, placeIn(store))
			if err == nil {
				admitted.Add(1)
				return
			}
			if !errors.Is(err, fleet.ErrFull) {
				t.Error(err)
			}
		})
	}
	racing.Wait()
	if got := admitted.Load(); got != 1 {
		t.Fatalf("a cap of one must admit one of %d, admitted %d", racers, got)
	}
}

func TestCheckProjectFollowsTheListOfTheHost(t *testing.T) {
	listed := placeable(hostName)
	listed.AllProjects, listed.Projects = false, []string{"app"}
	placement := placementOn(newStore(t, listed, placeable("open")), nil)
	cases := []struct {
		name    string
		host    string
		project string
		want    error
	}{
		{"on the list", hostName, "app", nil},
		{"off the list", hostName, "secret", fleet.ErrProjectNotAllowed},
		{"no project on a host with a list", hostName, "", fleet.ErrProjectMissing},
		{"any project on an open host", "open", "secret", nil},
		{"no project on an open host", "open", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := placement.CheckProject(tc.host, tc.project); !errors.Is(err, tc.want) {
				t.Fatalf("CheckProject = %v, want %v", err, tc.want)
			}
		})
	}
	if _, ok := errors.AsType[*fleet.NotFoundError](placement.CheckProject("nowhere", "app")); !ok {
		t.Fatal("a host that is not registered runs no project")
	}
}

func TestEnsureRepositoryRefusesAProjectOffTheList(t *testing.T) {
	listed := placeable(hostName)
	listed.AllProjects, listed.Projects = false, []string{"app"}
	placement := placementOn(newStore(t, listed, placeable("open")), nil)
	if err := placement.EnsureRepository(t.Context(), hostName, "secret", "/srv/work/secret"); !errors.Is(err, fleet.ErrProjectNotAllowed) {
		t.Fatalf("a project off the list must be refused before any clone, got %v", err)
	}
	if err := placement.EnsureRepository(t.Context(), hostName, "", "/srv/work"); !errors.Is(err, fleet.ErrProjectMissing) {
		t.Fatalf("a session with no project must be refused on a host with a list, got %v", err)
	}
	if err := placement.EnsureRepository(t.Context(), "open", "", "/srv/work"); err != nil {
		t.Fatalf("a session with no project has nothing to clone, got %v", err)
	}
}
