package fleet_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errUnreachable = errors.New("no route to host")

func candidate() *fleet.Candidate {
	return &fleet.Candidate{
		Name:      hostName,
		SSH:       hostTarget,
		Workspace: hostWorkspace,
		Key:       pinnedKey,
		Settings:  fleet.Change{Projects: new(fleet.EveryProject())},
	}
}

func ready() line {
	remote := &machine{reply: installable("Linux x86_64\n")}
	return line{run: scripted(remote.run), scan: presenting(pinnedKey)}
}

func add(ctx context.Context, store fleet.Store, connect fleet.Connector, wanted *fleet.Candidate) (fleet.Added, []fleet.Step, error) {
	var passed []fleet.Step
	added, err := deskOn(store, connect, withSource, wideRounds()).Add(ctx, wanted, func(step fleet.Step) { passed = append(passed, step) })
	return added, passed, err
}

func allSteps() []fleet.Step {
	return []fleet.Step{fleet.StepValidate, fleet.StepReach, fleet.StepKey, fleet.StepKnownHosts, fleet.StepProvision, fleet.StepRegister}
}

func TestAddRegistersAProvisionedAndPinnedHost(t *testing.T) {
	store := newStore(t)
	added, passed, err := add(t.Context(), store, ready(), candidate())
	if err != nil {
		t.Fatal(err)
	}
	if !added.Registered || !slices.Equal(passed, allSteps()) {
		t.Fatalf("registered = %t after %q, want every step passed", added.Registered, passed)
	}
	host := registered(t, store)
	if host.HostKey != pinnedKey || host.KnownHosts != store.KnownHostsFile(hostName) || host.Bin != installedBin {
		t.Fatalf("recorded %+v, want the pinned key and the installed binary", host)
	}
	if pin := readPin(t, store); pin != pinnedLine {
		t.Fatalf("pin = %q, want the line the host presents", pin)
	}
}

func TestAddWithoutAKeyOnlyReadsTheOnePresented(t *testing.T) {
	store := newStore(t)
	wanted := candidate()
	wanted.Key = ""
	added, passed, err := add(t.Context(), store, ready(), wanted)
	if err != nil {
		t.Fatal(err)
	}
	if added.Registered || added.Key.Fingerprint != pinnedKey || !slices.Equal(passed, allSteps()[:3]) {
		t.Fatalf("added %+v after %q, want the key alone", added, passed)
	}
	requireNothingKept(t, store)
}

func requireNothingKept(t *testing.T, store fleet.Store) {
	t.Helper()
	if _, found := store.FindHost(hostName); found {
		t.Fatal("a refused add must register nothing")
	}
	requireNoPin(t, store)
}

func requireNoPin(t *testing.T, store fleet.Store) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(filepath.Dir(store.KnownHostsFile(hostName)), "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("a refused add left %q behind", left)
	}
}

func TestAddRefusesACandidateItCannotRegister(t *testing.T) {
	is := func(want error) func(error) bool {
		return func(err error) bool { return errors.Is(err, want) }
	}
	cases := map[string]struct {
		edit    func(*fleet.Candidate)
		refused func(error) bool
	}{
		"no name":           {func(c *fleet.Candidate) { c.Name = "" }, is(fleet.ErrNameMissing)},
		"this machine":      {func(c *fleet.Candidate) { c.Name = fleet.Local }, is(fleet.ErrLocalReserved)},
		"no target":         {func(c *fleet.Candidate) { c.SSH = "" }, isA[*fleet.TargetMissingError]},
		"target is a flag":  {func(c *fleet.Candidate) { c.SSH = "-oProxyCommand=x" }, is(fleet.ErrTargetDash)},
		"relative path":     {func(c *fleet.Candidate) { c.Workspace = "work" }, isA[*fleet.WorkspaceError]},
		"no project choice": {func(c *fleet.Candidate) { c.Settings.Projects = nil }, is(fleet.ErrProjectsRequired)},
		"price when fixed":  {func(c *fleet.Candidate) { c.Settings.Start = &fleet.StartChange{At: new(time.Now())} }, is(fleet.ErrNotEphemeral)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			store := newStore(t)
			wanted := candidate()
			tc.edit(wanted)
			_, passed, err := add(t.Context(), store, ready(), wanted)
			if !tc.refused(err) {
				t.Fatalf("the add answered %v", err)
			}
			if len(passed) != 0 {
				t.Fatalf("the add passed %q, want it stopped at the validation", passed)
			}
			requireNothingKept(t, store)
		})
	}
}

func isA[T error](err error) bool {
	_, ok := errors.AsType[T](err)
	return ok
}

func TestAddStopsAtTheStepThatRefused(t *testing.T) {
	unprovisionable := ready()
	unprovisionable.run = scripted((&machine{reply: installable("Plan9 vax\n")}).run)
	cases := map[string]struct {
		connect line
		key     string
		passed  int
		want    error
	}{
		"unreachable":     {connect: line{scan: scanRefused(errUnreachable)}, key: pinnedKey, passed: 1, want: errUnreachable},
		"key mismatch":    {connect: ready(), key: otherKey, passed: 2, want: fleet.ErrKeyMismatch},
		"key format":      {connect: ready(), key: "pinned", passed: 2, want: fleet.ErrKeyFormat},
		"unprovisionable": {connect: unprovisionable, key: pinnedKey, passed: 4},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			store := newStore(t)
			wanted := candidate()
			wanted.Key = tc.key
			_, passed, err := add(t.Context(), store, tc.connect, wanted)
			if err == nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("the add answered %v, want %v", err, tc.want)
			}
			if !slices.Equal(passed, allSteps()[:tc.passed]) {
				t.Fatalf("the add passed %q, want %q", passed, allSteps()[:tc.passed])
			}
			requireNothingKept(t, store)
		})
	}
}

func TestAddNamesTheFileItCouldNotPinTheKeyIn(t *testing.T) {
	store := newStore(t)
	if err := os.WriteFile(filepath.Dir(store.KnownHostsFile(hostName)), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, passed, err := add(t.Context(), store, ready(), candidate())
	if failed, ok := errors.AsType[*fleet.KeyStoreError](err); !ok || failed.Path != store.KnownHostsFile(hostName) {
		t.Fatalf("the add answered %v, want the known_hosts file named", err)
	}
	if !slices.Equal(passed, allSteps()[:3]) {
		t.Fatalf("the add passed %q, want it stopped before the provisioning", passed)
	}
}

func TestAddCancelledByItsCallerSaysSo(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := add(ctx, newStore(t), line{scan: scanRefused(errUnreachable)}, candidate())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled add answered %v, want context.Canceled", err)
	}
}

func TestAddLeavesTheHostThatHasTheNameAlone(t *testing.T) {
	store := newStore(t)
	if _, _, err := add(t.Context(), store, ready(), candidate()); err != nil {
		t.Fatal(err)
	}
	second := candidate()
	second.SSH = "me@second"
	_, passed, err := add(t.Context(), store, ready(), second)
	if taken, ok := errors.AsType[*fleet.ExistsError](err); !ok || taken.Name != hostName {
		t.Fatalf("a second add of the name answered %v, want the taken name", err)
	}
	if len(passed) != 0 {
		t.Fatalf("the second add passed %q, want it stopped at the validation", passed)
	}
	if host := registered(t, store); host.SSH != hostTarget || readPin(t, store) != pinnedLine {
		t.Fatalf("the second add touched the first host: %+v", host)
	}
}

func TestAddLosingARaceForTheNameKeepsTheWinnersPin(t *testing.T) {
	store := newStore(t)
	winner := fleet.Host{Name: hostName, SSH: "me@winner"}
	remote := func(ctx context.Context, argv []string) *exec.Cmd {
		if argv[0] == "uname" {
			registerWinner(t, store, winner)
		}
		return installable("Linux x86_64\n")(ctx, argv)
	}
	_, _, err := add(t.Context(), store, line{run: scripted(remote), scan: presenting(pinnedKey)}, candidate())
	if !isA[*fleet.ExistsError](err) {
		t.Fatalf("the losing add answered %v, want the taken name", err)
	}
	if host := registered(t, store); host.SSH != winner.SSH || readPin(t, store) != "winner" {
		t.Fatalf("the losing add touched the winner: %+v pinned %q", host, readPin(t, store))
	}
	left, err := filepath.Glob(filepath.Join(filepath.Dir(store.KnownHostsFile(hostName)), "*"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(left, []string{store.KnownHostsFile(hostName)}) {
		t.Fatalf("known_hosts holds %q, want the winner's pin alone", left)
	}
}

func registerWinner(t *testing.T, store *state.State, winner fleet.Host) {
	t.Helper()
	if err := store.AddHost(winner); err != nil {
		t.Error(err)
	}
	if err := runner.PinHostKey(store.KnownHostsFile(hostName), runner.HostKey{Line: "winner"}); err != nil {
		t.Error(err)
	}
}

func TestRacingAddsRegisterOneHost(t *testing.T) {
	store := newStore(t)
	refusals := make([]error, 2)
	var adds sync.WaitGroup
	for index := range refusals {
		adds.Go(func() { _, _, refusals[index] = add(t.Context(), store, ready(), candidate()) })
	}
	adds.Wait()
	won := 0
	for _, err := range refusals {
		if err == nil {
			won++
		}
	}
	if won != 1 || readPin(t, store) != pinnedLine {
		t.Fatalf("%d adds won with the pin %q, want one winner: %v", won, readPin(t, store), refusals)
	}
}

func TestAddThatCannotBeSavedKeepsNoPin(t *testing.T) {
	full := errors.New("no space left on device")
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(string, []byte, os.FileMode) error { return full })
	_, passed, err := add(t.Context(), store, ready(), candidate())
	if !errors.Is(err, full) {
		t.Fatalf("the add answered %v, want the write that failed", err)
	}
	if !slices.Equal(passed, allSteps()[:5]) {
		t.Fatalf("the add passed %q, want it stopped at the registration", passed)
	}
	requireNoPin(t, store)
}

func TestAddSaysWhenItCouldNotCleanUp(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from removing the staged pin")
	}
	store := newStore(t)
	remote := func(ctx context.Context, argv []string) *exec.Cmd {
		if argv[0] == "uname" {
			sealed(t, filepath.Dir(store.KnownHostsFile(hostName)))
			return refuses(ctx)
		}
		return succeeds(ctx)
	}
	_, _, err := add(t.Context(), store, line{run: scripted(remote), scan: presenting(pinnedKey)}, candidate())
	unclean, ok := errors.AsType[*fleet.UncleanError](err)
	if !ok || unclean.Cause == nil || !errors.Is(unclean.Cleanup, os.ErrPermission) {
		t.Fatalf("the add answered %v, want its refusal and the cleanup that failed", err)
	}
}

func sealed(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Error(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("restoring the directory mode: %v", err)
		}
	})
}
