package schedulecmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/schedule/scheduler"
)

var errUnknownAgent = errors.New("unknown agent")

type book struct {
	rows []schedule.Schedule
}

func (b *book) SnapshotSchedules() []schedule.Schedule { return slices.Clone(b.rows) }

func (b *book) AddSchedule(sched schedule.Schedule) error {
	if b.find(sched.Name) != nil {
		return &schedule.ExistsError{Name: sched.Name}
	}
	b.rows = append(b.rows, sched)
	return nil
}

func (b *book) RemoveSchedule(name string, _ authz.Actor) (bool, error) {
	kept := slices.DeleteFunc(slices.Clone(b.rows), func(row schedule.Schedule) bool { return row.Name == name })
	removed := len(kept) != len(b.rows)
	b.rows = kept
	return removed, nil
}

func (b *book) SetSchedulePaused(name string, paused bool, _ authz.Actor) (bool, error) {
	row := b.find(name)
	if row == nil {
		return false, nil
	}
	row.Paused = paused
	return true, nil
}

func (b *book) StampScheduleRun(name, stampedAt string) error {
	if row := b.find(name); row != nil {
		row.LastRun = stampedAt
	}
	return nil
}

func (b *book) find(name string) *schedule.Schedule {
	for idx := range b.rows {
		if b.rows[idx].Name == name {
			return &b.rows[idx]
		}
	}
	return nil
}

type noProjects struct{}

func (noProjects) ProjectNamed(name string) (scheduler.Project, error) {
	return scheduler.Project{Name: name}, nil
}

func (noProjects) SessionProjectName(string) string { return "" }

func (noProjects) RequireProjectWriter(string, authz.Actor) error { return nil }

type bench struct {
	reg       *cli.Registry
	book      *book
	fired     []string
	fireFault error
}

func (b *bench) fire(_ context.Context, name string) error {
	if b.fireFault != nil {
		return b.fireFault
	}
	b.fired = append(b.fired, name)
	return nil
}

func newBench(t *testing.T) *bench {
	t.Helper()
	bench := &bench{reg: cli.NewRegistry(clitext.NewMessages()), book: &book{}}
	node, err := Family(Needs{
		Messages: clitext.NewMessages(),
		Lang:     func() i18n.Language { return i18n.English },
		Desk: scheduler.NewDesk(scheduler.DeskNeeds{
			Book:         bench.book,
			Projects:     noProjects{},
			ActorOf:      func(string) (authz.Actor, error) { return authz.PersonActor("sam"), nil },
			RequireAgent: func(_, name string) error { return requireScout(name) },
			SessionLive:  func(string) bool { return false },
			Fire:         bench.fire,
		}),
		Now: func() (time.Time, error) { return time.Now(), nil },
	})
	if err != nil {
		t.Fatalf("Family: %v", err)
	}
	if err := bench.reg.MountNative(node); err != nil {
		t.Fatalf("MountNative: %v", err)
	}
	return bench
}

func requireScout(name string) error {
	if name != "scout" {
		return errUnknownAgent
	}
	return nil
}

func operator(t *testing.T) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
}

func dispatchText(ctx context.Context, reg *cli.Registry, args []string) (string, error) {
	res, err := reg.Dispatch(ctx, args)
	return cli.Render(clitext.NewMessages(), res, err, false, i18n.English)
}

func TestScheduleAddRefusesWhatCannotRun(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	cases := []struct {
		name string
		args []string
	}{
		{"no target", []string{"schedule", "add", "--name", "d", "--every", "30m", "--task", "t"}},
		{"two targets", []string{"schedule", "add", "--name", "d", "--agent", "scout", "--session", "s", "--every", "30m", "--task", "t"}},
		{"two cadences", []string{"schedule", "add", "--name", "d", "--agent", "scout", "--every", "30m", "--cron", "0 9 * * *", "--task", "t"}},
		{"unknown agent", []string{"schedule", "add", "--name", "d", "--agent", "ghost", "--every", "30m", "--task", "t"}},
		{"bad cron", []string{"schedule", "add", "--name", "d", "--agent", "scout", "--cron", "0 9 * *", "--task", "t"}},
		{"bad every", []string{"schedule", "add", "--name", "d", "--agent", "scout", "--every", "soon", "--task", "t"}},
		{"bad grace", []string{"schedule", "add", "--name", "d", "--agent", "scout", "--every", "30m", "--task", "t", "--grace", "later"}},
	}
	for _, tc := range cases {
		if _, err := reg.Dispatch(operator(t), tc.args); err == nil {
			t.Errorf("schedule add (%s) accepted, want an error", tc.name)
		}
	}
	if got := st.SnapshotSchedules(); len(got) != 0 {
		t.Fatalf("SnapshotSchedules = %+v, want nothing written by a refused add", got)
	}
}

func TestScheduleAddStampsCreatedAtSoTheFirstWindowIsCounted(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	if _, err := reg.Dispatch(operator(t), []string{
		"schedule", "add", "--name", "digest",
		"--agent", "scout", "--every", "30m", "--task", "t",
	}); err != nil {
		t.Fatalf("schedule add: %v", err)
	}
	got := st.SnapshotSchedules()
	if len(got) != 1 || got[0].CreatedAt == "" {
		t.Fatalf("SnapshotSchedules = %+v, want a row carrying its creation stamp", got)
	}
	if got[0].LastRun != "" {
		t.Errorf("LastRun = %q, want empty on a fresh schedule", got[0].LastRun)
	}
}

func TestScheduleAddThenListThenRemove(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	ctx := operator(t)
	if _, err := reg.Dispatch(ctx, []string{
		"schedule", "add", "--name", "digest",
		"--agent", "scout", "--cron", "0 9 * * 1-5", "--task", "read the PRs",
	}); err != nil {
		t.Fatalf("schedule add: %v", err)
	}
	assertDuplicateScheduleRefused(ctx, t, reg)
	assertDigestListed(ctx, t, reg)
	assertDigestPaused(ctx, t, reg, st, "pause", true)
	assertDigestPaused(ctx, t, reg, st, "resume", false)
	if _, err := reg.Dispatch(ctx, []string{"schedule", "rm", "--name", "digest"}); err != nil {
		t.Fatalf("schedule rm: %v", err)
	}
	if got := st.SnapshotSchedules(); len(got) != 0 {
		t.Fatalf("SnapshotSchedules = %+v, want nothing left", got)
	}
	assertUnknownScheduleRejected(ctx, t, reg)
}

func assertDuplicateScheduleRefused(ctx context.Context, t *testing.T, reg *cli.Registry) {
	t.Helper()
	if _, err := reg.Dispatch(ctx, []string{
		"schedule", "add", "--name", "digest",
		"--agent", "scout", "--every", "30m", "--task", "other",
	}); err == nil {
		t.Error("a duplicate name was accepted, want an error")
	}
}

func assertDigestListed(ctx context.Context, t *testing.T, reg *cli.Registry) {
	t.Helper()
	out, err := dispatchText(ctx, reg, []string{"schedule", "list"})
	if err != nil {
		t.Fatalf("schedule list: %v", err)
	}
	for _, want := range []string{"digest", "agent:scout", "cron 0 9 * * 1-5", "live"} {
		if !strings.Contains(out, want) {
			t.Errorf("schedule list = %q, want it to carry %q", out, want)
		}
	}
}

func assertDigestPaused(ctx context.Context, t *testing.T, reg *cli.Registry, st *book, verb string, wantPaused bool) {
	t.Helper()
	if _, err := reg.Dispatch(ctx, []string{"schedule", verb, "--name", "digest"}); err != nil {
		t.Fatalf("schedule %s: %v", verb, err)
	}
	got := st.SnapshotSchedules()
	if len(got) != 1 || got[0].Paused != wantPaused {
		t.Fatalf("SnapshotSchedules = %+v, want paused=%v", got, wantPaused)
	}
}

func assertUnknownScheduleRejected(ctx context.Context, t *testing.T, reg *cli.Registry) {
	t.Helper()
	for _, verb := range []string{"rm", "pause", "resume"} {
		if _, err := reg.Dispatch(ctx, []string{"schedule", verb, "--name", "digest"}); err == nil {
			t.Errorf("schedule %s on an unknown name accepted, want an error", verb)
		}
	}
}

func TestScheduleResumeRestartsTheCadenceFromNow(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	ctx := operator(t)
	if _, err := reg.Dispatch(ctx, []string{
		"schedule", "add", "--name", "digest",
		"--agent", "scout", "--every", "30m", "--task", "t",
	}); err != nil {
		t.Fatalf("schedule add: %v", err)
	}
	for _, verb := range []string{"pause", "resume"} {
		if _, err := reg.Dispatch(ctx, []string{"schedule", verb, "--name", "digest"}); err != nil {
			t.Fatalf("schedule %s: %v", verb, err)
		}
	}
	got := st.SnapshotSchedules()
	if len(got) != 1 || got[0].LastRun == "" {
		t.Fatalf("SnapshotSchedules = %+v, want the anchor moved to the resume", got)
	}
	if schedule.Due(got[0], time.Now()) {
		t.Error("the resumed schedule is already due, want its next window half an hour out")
	}
}

func TestScheduleAddSaysWhenTheNamedSessionIsNotThere(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	out, err := dispatchText(operator(t), reg, []string{
		"schedule", "add", "--name", "digest",
		"--session", "typo", "--every", "30m", "--task", "t",
	})
	if err != nil {
		t.Fatalf("schedule add: %v", err)
	}
	if !strings.Contains(out, "typo") || !strings.Contains(out, "no session named") {
		t.Fatalf("schedule add = %q, want it to name the session it cannot see", out)
	}
	if got := st.SnapshotSchedules(); len(got) != 1 {
		t.Fatalf("SnapshotSchedules = %+v, want the schedule written anyway", got)
	}
}

func TestScheduleListCountsTheNextWindowFromTheAnchor(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	anchor := time.Now().Add(-8 * time.Hour).UTC().Truncate(time.Second)
	if err := st.AddSchedule(schedule.Schedule{
		Name: "digest", Session: "live", Every: "24h", Task: "t",
		CreatedAt: anchor.Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("AddSchedule: %v", err)
	}
	out, err := dispatchText(operator(t), reg, []string{"schedule", "list"})
	if err != nil {
		t.Fatalf("schedule list: %v", err)
	}
	want := anchor.Add(24 * time.Hour).Local().Format(time.RFC3339)
	if !strings.Contains(out, "next "+want) {
		t.Fatalf("schedule list = %q, want the window at %s", out, want)
	}
}

func TestScheduleListNamesNoWindowForAPausedSchedule(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	if err := st.AddSchedule(schedule.Schedule{
		Name: "digest", Session: "live", Every: "1h", Task: "t", Paused: true,
		CreatedAt: time.Now().Add(-8 * time.Hour).UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("AddSchedule: %v", err)
	}
	out, err := dispatchText(operator(t), reg, []string{"schedule", "list"})
	if err != nil {
		t.Fatalf("schedule list: %v", err)
	}
	if !strings.Contains(out, "next -") {
		t.Fatalf("schedule list = %q, want no window named for a paused schedule", out)
	}
}

func TestScheduleListSaysWhenThereIsNothing(t *testing.T) {
	reg := newBench(t).reg
	out, err := dispatchText(operator(t), reg, []string{"schedule", "list"})
	if err != nil {
		t.Fatalf("schedule list: %v", err)
	}
	if !strings.Contains(out, "no schedules") {
		t.Fatalf("schedule list = %q, want it to say there are none", out)
	}
}

func TestScheduleRunFiresTheNamedSchedule(t *testing.T) {
	bench := newBench(t)
	if _, err := bench.reg.Dispatch(operator(t), []string{"schedule", "run", "--name", "digest"}); err != nil {
		t.Fatalf("schedule run: %v", err)
	}
	if len(bench.fired) != 1 || bench.fired[0] != "digest" {
		t.Fatalf("fired = %v, want digest", bench.fired)
	}
	bench.fireFault = &schedule.NotFoundError{Name: "ghost"}
	_, err := bench.reg.Dispatch(operator(t), []string{"schedule", "run", "--name", "ghost"})
	if missing, ok := errors.AsType[*schedule.NotFoundError](err); !ok || missing.Name != "ghost" {
		t.Errorf("schedule run ghost: err = %v, want the refusal of the scheduler", err)
	}
}

func TestScheduleAddRefusesANameAlreadyTaken(t *testing.T) {
	bench := newBench(t)
	reg, st := bench.reg, bench.book
	add := []string{"schedule", "add", "--name", "d", "--agent", "scout", "--every", "30m", "--task", "t"}
	if _, err := reg.Dispatch(operator(t), add); err != nil {
		t.Fatal(err)
	}
	_, err := reg.Dispatch(operator(t), add)
	if taken, ok := errors.AsType[*schedule.ExistsError](err); !ok || taken.Name != "d" {
		t.Fatalf("a second schedule named d: err = %v, want a schedule.ExistsError naming d", err)
	}
	if got := st.SnapshotSchedules(); len(got) != 1 {
		t.Fatalf("SnapshotSchedules = %d, want 1", len(got))
	}
}
