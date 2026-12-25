package host

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/schedule/schedulecmd"
	"github.com/Herrscherd/herrscher/core/internal/schedule/scheduler"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func testScheduleRegistry(t *testing.T, st *state.State, slot *schedulerSlot) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, fakeAgents{known: map[string]bool{"scout": true}}, slot); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	return reg
}

func scheduleAs(t *testing.T, st *state.State, principal string, args ...string) error {
	t.Helper()
	_, err := testScheduleRegistry(t, st, &schedulerSlot{}).Dispatch(withPrincipal(authz.Principal{ID: principal}), append([]string{schedulecmd.FamilyName}, args...))
	return err
}

func addNightlyAs(t *testing.T, st *state.State, principal string) error {
	t.Helper()
	return scheduleAs(t, st, principal, "add", "--name", "nightly", "--session", "lead", "--task", "build", "--every", "1h")
}

func storedNightly(st *state.State) (schedule.Schedule, bool) {
	schedules := st.SnapshotSchedules()
	for idx := range schedules {
		if schedules[idx].Name == "nightly" {
			return schedules[idx], true
		}
	}
	return schedule.Schedule{}, false
}

type recordingCreator struct {
	specs      []contracts.CreateSession
	principals []string
}

func (r *recordingCreator) Create(ctx context.Context, spec contracts.CreateSession) (contracts.Result, error) {
	r.specs = append(r.specs, spec)
	r.principals = append(r.principals, authz.PrincipalFrom(ctx).ID)
	return contracts.Result{}, nil
}

func TestScheduleRunNeedsALiveDaemon(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	err := scheduleAs(t, st, authz.LocalPrincipal, "run", "--name", "digest")
	if refused, ok := errors.AsType[*scheduler.NoDaemonError](err); !ok || refused.Name != "digest" {
		t.Fatalf("schedule run without a daemon: err = %v, want a NoDaemonError naming digest", err)
	}
}

func TestScheduleRunReachesTheSchedulerOfTheDaemon(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutSchedule(schedule.Schedule{Name: "digest", Agent: "scout", Project: "shop", Every: "30m", Task: "read"}); err != nil {
		t.Fatal(err)
	}
	creator := &recordingCreator{}
	var handed []string
	seed := func(session, task string) bool {
		handed = append(handed, session+"|"+task)
		return true
	}
	slot := &schedulerSlot{sched: newHostScheduler(st, creator, seed, time.Now, time.Minute, slog.New(slog.DiscardHandler))}
	if _, err := testScheduleRegistry(t, st, slot).Dispatch(WithLocalOperator(t.Context()), []string{"schedule", "run", "--name", "digest"}); err != nil {
		t.Fatalf("schedule run: %v", err)
	}
	if len(creator.specs) != 1 || creator.specs[0].Name != "schedule-digest" || creator.specs[0].Agent != "scout" || creator.specs[0].Project != "shop" {
		t.Fatalf("created = %+v, want schedule-digest for scout in shop", creator.specs)
	}
	if creator.principals[0] != authz.LocalPrincipal {
		t.Fatalf("created as %q, want the local operator", creator.principals[0])
	}
	if len(handed) != 1 || handed[0] != "schedule-digest|read" {
		t.Fatalf("handed = %v, want the task in schedule-digest", handed)
	}
}

func TestAnArchivedSessionIsNotLiveForTheSchedules(t *testing.T) {
	sessions := sessionRows{{Name: "live"}, {Name: "old", Archived: true}}
	if !liveSessionNamed(sessions, "live") {
		t.Error("live is not seen, want it live")
	}
	if liveSessionNamed(sessions, "old") {
		t.Error("an archived session counts as live")
	}
}

type sessionRows []state.Session

func (r sessionRows) SnapshotSessions() []state.Session { return r }

func TestScheduleVerbsAreInTheRealRegistry(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(WithLocalOperator(context.Background()))
	defer cancel()
	dir := t.TempDir()
	st := state.NewState(filepath.Join(dir, "s.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "s.json"), DefaultCmd: "banyan"}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	if _, dispatchErr := reg.Dispatch(ctx, []string{
		"schedule", "add", "--name", "digest",
		"--session", "live", "--every", "30m", "--task", "read the PRs",
	}); dispatchErr != nil {
		t.Fatalf("schedule add: %v", dispatchErr)
	}
	out, err := dispatchText(ctx, reg, []string{"schedule", "list"})
	if err != nil {
		t.Fatalf("schedule list: %v", err)
	}
	if !strings.Contains(out, "digest") {
		t.Fatalf("schedule list = %q, want the row just added", out)
	}
	for _, verb := range []string{"pause", "resume", "rm"} {
		if _, err := reg.Dispatch(ctx, []string{"schedule", verb, "--name", "digest"}); err != nil {
			t.Fatalf("schedule %s: %v", verb, err)
		}
	}
	if _, err := reg.Dispatch(ctx, []string{"schedule", "run", "--name", "digest"}); err == nil {
		t.Error("schedule run without a daemon accepted, want an error")
	}
}
