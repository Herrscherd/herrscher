package fleet_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func startMoment() time.Time {
	return time.Date(2026, 12, 26, 9, 30, 0, 0, time.FixedZone("CET", 3600))
}

func ephemeralWithCommand(reachable bool) fleet.Host {
	answers := reachable
	return fleet.Host{
		Name:         hostName,
		SSH:          hostTarget,
		Workspace:    hostWorkspace,
		Ephemeral:    true,
		StartCommand: []string{"wake", hostName},
		Reachable:    &answers,
	}
}

func startRounds(wait time.Duration) fleet.Rounds {
	return fleet.Rounds{Version: wideRound, Reach: wideRound, Probe: wideRound, Launch: wideRound, Wait: wait, Poll: 5 * time.Millisecond}
}

func launchRecorder(output []byte, err error) (fleet.Launcher, *atomic.Int32) {
	var calls atomic.Int32
	return func(context.Context, []string) ([]byte, error) {
		calls.Add(1)
		return output, err
	}, &calls
}

func answeringAfter(launched *atomic.Bool) scripted {
	return func(ctx context.Context, argv []string) *exec.Cmd {
		if argv[0] == reachStep && !launched.Load() {
			return refuses(ctx)
		}
		return succeeds(ctx)
	}
}

func startDesk(store *state.State, reply scripted, launch fleet.Launcher, rounds fleet.Rounds) *fleet.Desk {
	return fleet.NewDesk(fleet.Needs{
		Hosts:   store,
		Connect: line{run: reply},
		Source:  withoutSource,
		Now:     startMoment,
		Rounds:  rounds,
		Launch:  launch,
	})
}

func TestStartOfAnUnknownHostIsRefusedBeforeAnyLaunch(t *testing.T) {
	launch, calls := launchRecorder(nil, nil)
	desk := startDesk(newStore(t), onSteps(refuses, reachStep), launch, startRounds(time.Second))
	if err := desk.Start(context.Background(), hostName); err == nil {
		t.Fatal("Start of an unknown host succeeded")
	}
	if calls.Load() != 0 {
		t.Fatalf("launched %d times for an unknown host", calls.Load())
	}
}

func TestStartRefusesAHostWithoutStartCommand(t *testing.T) {
	host := ephemeralWithCommand(false)
	host.StartCommand = nil
	launch, calls := launchRecorder(nil, nil)
	desk := startDesk(newStore(t, host), onSteps(refuses, reachStep), launch, startRounds(time.Second))
	if err := desk.Start(context.Background(), hostName); !errors.Is(err, fleet.ErrNoStartCommand) {
		t.Fatalf("Start = %v, want %v", err, fleet.ErrNoStartCommand)
	}
	if calls.Load() != 0 {
		t.Fatalf("launched %d times without a start command", calls.Load())
	}
}

func TestStartLaunchesNothingWhenTheHostAlreadyAnswers(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	launch, calls := launchRecorder(nil, nil)
	desk := startDesk(store, onSteps(succeeds, reachStep), launch, startRounds(time.Second))
	if err := desk.Start(context.Background(), hostName); !errors.Is(err, fleet.ErrAlreadyReachable) {
		t.Fatalf("Start = %v, want %v", err, fleet.ErrAlreadyReachable)
	}
	if calls.Load() != 0 {
		t.Fatalf("launched %d times for a host that answers", calls.Load())
	}
	if registered(t, store).StartAt != nil {
		t.Fatal("a host that was not started got a start time")
	}
	if registered(t, store).StartSeconds != nil {
		t.Fatal("a host that was not started got a measured start duration")
	}
}

func TestStartReportsTheExitCodeAndTheRedactedOutput(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	exitErr := exec.CommandContext(t.Context(), "sh", "-c", "exit 3").Run()
	launch, _ := launchRecorder([]byte("TOKEN=canary-secret ./wake failed"), exitErr)
	desk := startDesk(store, onSteps(refuses, reachStep), launch, startRounds(time.Second))
	err := desk.Start(context.Background(), hostName)
	failure, ok := errors.AsType[*fleet.StartError](err)
	if !ok || !failure.Exited || failure.Code != 3 {
		t.Fatalf("Start = %v, want a StartError with exit code 3", err)
	}
	if strings.Contains(failure.Output, "canary-secret") {
		t.Fatalf("Start output %q leaks a secret", failure.Output)
	}
}

func TestStartReportsAProgramThatDoesNotStart(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	missing := &exec.Error{Name: "wake", Err: exec.ErrNotFound}
	launch, _ := launchRecorder(nil, missing)
	desk := startDesk(store, onSteps(refuses, reachStep), launch, startRounds(time.Second))
	err := desk.Start(context.Background(), hostName)
	failure, ok := errors.AsType[*fleet.StartError](err)
	if !ok || failure.Exited || failure.Program != "wake" {
		t.Fatalf("Start = %v, want a StartError for the program wake that does not start", err)
	}
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("Start = %v, want the cause kept", err)
	}
}

func TestAStartThatSucceedsMarksTheHostAnswering(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	var launched atomic.Bool
	launch := func(context.Context, []string) ([]byte, error) {
		launched.Store(true)
		return nil, nil
	}
	desk := startDesk(store, answeringAfter(&launched), launch, startRounds(2*time.Second))
	if err := desk.Start(context.Background(), hostName); err != nil {
		t.Fatalf("Start = %v", err)
	}
	host := registered(t, store)
	if host.Reachable == nil || !*host.Reachable || host.ReachableAt == nil || !host.ReachableAt.Equal(startMoment().UTC()) {
		t.Fatalf("after a successful start Reachable = %v at %v, want true at %v", host.Reachable, host.ReachableAt, startMoment().UTC())
	}
	if host.Startable() {
		t.Fatal("a host that just started is still startable")
	}
}

func TestAStartOfAHostThatAlreadyAnswersMarksItAnswering(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	launch, _ := launchRecorder(nil, nil)
	desk := startDesk(store, onSteps(succeeds, reachStep), launch, startRounds(time.Second))
	if err := desk.Start(context.Background(), hostName); !errors.Is(err, fleet.ErrAlreadyReachable) {
		t.Fatalf("Start = %v, want %v", err, fleet.ErrAlreadyReachable)
	}
	host := registered(t, store)
	if host.Reachable == nil || !*host.Reachable || host.Startable() {
		t.Fatalf("a host that answers is still startable: Reachable = %v", host.Reachable)
	}
}

func TestTheStartLaunchIsBoundedToTwoMinutes(t *testing.T) {
	if got := fleet.DefaultRounds().Launch; got != 2*time.Minute {
		t.Fatalf("launch bound = %v, want 2m0s", got)
	}
	rounds := fleet.DefaultRounds()
	if fleet.StartLimit < rounds.Launch+rounds.Wait {
		t.Fatalf("StartLimit = %v does not cover the launch and the wait", fleet.StartLimit)
	}
}

func TestStartWaitsForTheHostAndRecordsWhenItStarted(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	var launched atomic.Bool
	launch := func(context.Context, []string) ([]byte, error) {
		launched.Store(true)
		return nil, nil
	}
	desk := startDesk(store, answeringAfter(&launched), launch, startRounds(2*time.Second))
	if err := desk.Start(context.Background(), hostName); err != nil {
		t.Fatalf("Start = %v", err)
	}
	got := registered(t, store).StartAt
	if got == nil || !got.Equal(startMoment()) || got.Location() != time.UTC {
		t.Fatalf("StartAt = %v, want %v in UTC", got, startMoment().UTC())
	}
}

func TestStartIsStillSilentWhenTheHostNeverAnswers(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	launch, calls := launchRecorder(nil, nil)
	desk := startDesk(store, onSteps(refuses, reachStep), launch, startRounds(30*time.Millisecond))
	if err := desk.Start(context.Background(), hostName); !errors.Is(err, fleet.ErrStillSilent) {
		t.Fatalf("Start = %v, want %v", err, fleet.ErrStillSilent)
	}
	if calls.Load() != 1 {
		t.Fatalf("launched %d times, want 1", calls.Load())
	}
	if registered(t, store).StartAt != nil {
		t.Fatal("a host that never answered got a start time")
	}
}

func TestStartRefusesASecondStartOfTheSameHost(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	entered := make(chan struct{})
	release := make(chan struct{})
	launch := func(context.Context, []string) ([]byte, error) {
		close(entered)
		<-release
		return nil, nil
	}
	desk := startDesk(store, onSteps(refuses, reachStep), launch, startRounds(30*time.Millisecond))
	first := make(chan error, 1)
	go func() { first <- desk.Start(context.Background(), hostName) }()
	<-entered
	if err := desk.Start(context.Background(), hostName); !errors.Is(err, fleet.ErrStartInProgress) {
		t.Fatalf("second Start = %v, want %v", err, fleet.ErrStartInProgress)
	}
	close(release)
	if err := <-first; !errors.Is(err, fleet.ErrStillSilent) {
		t.Fatalf("first Start = %v, want %v", err, fleet.ErrStillSilent)
	}
}

func TestAHostIsStartableOnlyWhenEphemeralWithACommandAndSeenUnreachable(t *testing.T) {
	unreachable := false
	cases := map[string]struct {
		host fleet.Host
		want bool
	}{
		"unreachable": {host: ephemeralWithCommand(false), want: true},
		"reachable":   {host: ephemeralWithCommand(true)},
		"never seen":  {host: fleet.Host{Name: hostName, Ephemeral: true, StartCommand: []string{"wake"}}},
		"no command":  {host: fleet.Host{Name: hostName, Ephemeral: true, Reachable: &unreachable}},
		"not ephemeral": {host: func() fleet.Host {
			host := ephemeralWithCommand(false)
			host.Ephemeral = false
			return host
		}()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.host.Startable(); got != tc.want {
				t.Fatalf("Startable() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestStartCommandNeedsAnEphemeralHost(t *testing.T) {
	host := fleet.Host{Name: hostName}
	command := []string{"wake"}
	if err := (fleet.Change{StartCommand: &command}).Apply(&host); !errors.Is(err, fleet.ErrNotEphemeral) {
		t.Fatalf("Apply = %v, want %v", err, fleet.ErrNotEphemeral)
	}
}

func TestAnEmptyStartCommandClearsTheHostsCommand(t *testing.T) {
	host := ephemeralWithCommand(false)
	empty := []string{}
	if err := (fleet.Change{StartCommand: &empty}).Apply(&host); err != nil {
		t.Fatal(err)
	}
	if len(host.StartCommand) != 0 {
		t.Fatalf("StartCommand = %q, want it cleared", host.StartCommand)
	}
}

func TestStartRecordsHowLongTheHostTookToComeUp(t *testing.T) {
	store := newStore(t, ephemeralWithCommand(false))
	var launched atomic.Bool
	var elapsed atomic.Int64
	launch := func(context.Context, []string) ([]byte, error) {
		launched.Store(true)
		elapsed.Store(int64(42 * time.Second))
		return nil, nil
	}
	clock := func() time.Time { return startMoment().Add(time.Duration(elapsed.Load())) }
	desk := fleet.NewDesk(fleet.Needs{
		Hosts:   store,
		Connect: line{run: answeringAfter(&launched)},
		Source:  withoutSource,
		Now:     clock,
		Rounds:  startRounds(time.Second),
		Launch:  launch,
	})
	if err := desk.Start(context.Background(), hostName); err != nil {
		t.Fatalf("Start = %v", err)
	}
	seconds := registered(t, store).StartSeconds
	if seconds == nil || *seconds != 42 {
		t.Fatalf("StartSeconds = %v, want 42", seconds)
	}
}
