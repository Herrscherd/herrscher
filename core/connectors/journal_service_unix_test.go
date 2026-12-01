//go:build !windows

package connectors

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/drives/drivestest"
)

func journalRig(t *testing.T) (drivestest.Rclone, Service, Caller) {
	t.Helper()
	fake := drivestest.Install(t)
	catalog := Open(filepath.Join(t.TempDir(), "drives"))
	if err := catalog.Add(t.Context(), Drive{Name: "gdrive", Kind: KindGoogleDrive, Default: AccessWrite}); err != nil {
		t.Fatal(err)
	}
	return fake, NewService(catalog, NewRclone(fake.Command, catalog.RcloneConfig())), Caller{Session: "s1", Incarnation: "s1", Agent: "karamon", Worktree: t.TempDir()}
}

func TestEveryReadThatRunsIsJournaledWithItsPath(t *testing.T) {
	fake, service, caller := journalRig(t)
	fake.Put(t, "gdrive", "decoy.md", "d")
	fake.Put(t, "gdrive", "secret.md", "s")
	for range RefusalsPerWindow + 1 {
		if _, err := service.Read(t.Context(), caller, "gdrive", "decoy.md"); err != nil {
			t.Fatal(err)
		}
	}
	if content, err := service.Read(t.Context(), caller, "gdrive", "secret.md"); err != nil || content != "s" {
		t.Fatalf("Read = %q, %v", content, err)
	}
	log, err := service.Log(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Entries) != RefusalsPerWindow+2 || log.Entries[len(log.Entries)-1].Path != "secret.md" {
		t.Fatalf("journal holds %d entries, last %+v, want every read and secret.md last", len(log.Entries), log.Entries[len(log.Entries)-1])
	}
}

func TestAReadPastTheOperationCapNeverRuns(t *testing.T) {
	fake, service, caller := journalRig(t)
	fake.Put(t, "gdrive", "secret.md", "s")
	now := time.Now().UTC()
	for range OperationsPerWindow {
		if err := service.Catalog().Journal().Reserve(t.Context(), caller.Session, now); err != nil {
			t.Fatal(err)
		}
	}
	_, err := service.Read(t.Context(), caller, "gdrive", "secret.md")
	if _, capped := errors.AsType[*OperationCapError](err); !capped {
		t.Fatalf("err = %v, want an OperationCapError", err)
	}
	if runs := strings.Join(fake.Runs(t), "\n"); strings.Contains(runs, " cat ") || strings.Contains(runs, "--stat") {
		t.Fatalf("rclone ran past the cap:\n%s", runs)
	}
	log, err := service.Log(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil || len(log.Entries) != 1 || log.Entries[0].Outcome != OutcomeRefused {
		t.Fatalf("journal = %+v, %v, want the refusal", log.Entries, err)
	}
}

func TestAnOperationWhoseEntryCannotBeWrittenWithholdsItsResult(t *testing.T) {
	fake, service, caller := journalRig(t)
	fake.Put(t, "gdrive", "secret.md", "s")
	if err := os.MkdirAll(filepath.Join(service.Catalog().Journal().dir, fileKey(caller.Session)+activitySuffix), 0o700); err != nil {
		t.Fatal(err)
	}
	content, err := service.Read(t.Context(), caller, "gdrive", "secret.md")
	if _, unjournaled := errors.AsType[*JournalError](err); !unjournaled || content != "" {
		t.Fatalf("Read = %q, %v, want nothing and a JournalError", content, err)
	}
	if _, copyErr := service.ReadTo(t.Context(), caller, "gdrive", "secret.md", "copy.md"); copyErr == nil {
		t.Fatal("a copy whose entry could not be written succeeded")
	}
	entries, err := os.ReadDir(caller.Worktree)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the worktree holds %v, %v, want nothing", entries, err)
	}
	if _, _, err := service.List(t.Context(), caller, "gdrive", "x"); err == nil {
		t.Fatal("a listing whose entry could not be written succeeded")
	}
}

func TestAnUnsentWriteIsCappedAndNeverFillsTheWritesFile(t *testing.T) {
	_, service, caller := journalRig(t)
	for range RefusalsPerWindow + 10 {
		if _, err := service.Write(t.Context(), caller, "gdrive", "a.md", "missing.md"); err == nil {
			t.Fatal("a write from a missing file succeeded")
		}
	}
	journal := service.Catalog().Journal()
	if _, err := os.Stat(filepath.Join(journal.dir, fileKey(caller.Session)+writesSuffix)); err == nil {
		t.Fatal("an unsent write reached the file of the writes")
	}
	log, err := service.Log(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil || len(log.Entries) != RefusalsPerWindow {
		t.Fatalf("journal holds %d entries, %v, want %d", len(log.Entries), err, RefusalsPerWindow)
	}
	for _, entry := range log.Entries {
		if entry.Outcome != OutcomeUnsent {
			t.Fatalf("entry %+v, want unsent", entry)
		}
	}
}

func TestADoneWriteGoesToTheWritesFileUncapped(t *testing.T) {
	fake, service, caller := journalRig(t)
	if err := os.WriteFile(filepath.Join(caller.Worktree, "out.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range RefusalsPerWindow + 5 {
		if _, err := service.Write(t.Context(), caller, "gdrive", "a.md", "out.md"); err != nil {
			t.Fatal(err)
		}
	}
	if got := fake.Get(t, "gdrive", "a.md"); got != "x" {
		t.Fatalf("remote = %q", got)
	}
	raw, err := os.ReadFile(filepath.Join(service.Catalog().Journal().dir, fileKey(caller.Session)+writesSuffix))
	if err != nil || strings.Count(string(raw), "\n") != RefusalsPerWindow+5 {
		t.Fatalf("writes file holds %d lines, %v, want every write", strings.Count(string(raw), "\n"), err)
	}
}

func TestAWriteThatNeverStartedIsUnsent(t *testing.T) {
	fake, service, caller := journalRig(t)
	if err := os.WriteFile(filepath.Join(caller.Worktree, "out.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.Write(ctx, caller, "gdrive", "a.md", "out.md"); err == nil {
		t.Fatal("a write on a cancelled context succeeded")
	}
	if runs := fake.Runs(t); len(runs) != 0 {
		t.Fatalf("rclone ran: %q", runs)
	}
	if _, err := os.Stat(filepath.Join(service.Catalog().Journal().dir, fileKey(caller.Session)+writesSuffix)); err == nil {
		t.Fatal("a write that never started went to the file of the writes that reached the drive")
	}
	log, err := service.Log(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil || len(log.Entries) != 1 || log.Entries[0].Outcome != OutcomeUnsent {
		t.Fatalf("journal = %+v, %v, want one unsent write", log.Entries, err)
	}
}

func TestAWriteWhoseEntryIsLostIsLoggedWithItsDriveAndPath(t *testing.T) {
	fake, service, caller := journalRig(t)
	if err := os.WriteFile(filepath.Join(caller.Worktree, "out.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(service.Catalog().Journal().dir, fileKey(caller.Session)+writesSuffix), 0o700); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	_, err := service.Write(t.Context(), caller, "gdrive", "Neublox/a.md", "out.md")
	if _, lost := errors.AsType[*JournalError](err); !lost {
		t.Fatalf("err = %v, want a JournalError", err)
	}
	if got := fake.Get(t, "gdrive", "Neublox/a.md"); got != "x" {
		t.Fatalf("remote = %q, want the write that reached it", got)
	}
	for _, want := range []string{"level=WARN", "drive=gdrive", "path=Neublox/a.md", "session=s1"} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("log %q lacks %q", logged.String(), want)
		}
	}
}

func TestACopyWhoseRenameFailsIsJournaledAsFailed(t *testing.T) {
	fake, service, caller := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	if err := os.MkdirAll(filepath.Join(caller.Worktree, "busy", "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadTo(t.Context(), caller, "gdrive", "a.md", "busy"); err == nil {
		t.Fatal("a copy over a folder succeeded")
	}
	log, err := service.Log(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil || len(log.Entries) != 2 || log.Entries[1].Outcome != OutcomeFailed || !strings.Contains(log.Entries[1].Reason, "busy") {
		t.Fatalf("journal = %+v, %v, want the read then its failed rename", log.Entries, err)
	}
	entries, err := os.ReadDir(caller.Worktree)
	if err != nil || len(entries) != 1 {
		t.Fatalf("worktree holds %v, %v, want the folder alone", entries, err)
	}
}

func TestACopyWhoseEntryFailsLeavesTheTargetAsItWas(t *testing.T) {
	fake, service, caller := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "from the drive")
	target := filepath.Join(caller.Worktree, "notes.md")
	if err := os.WriteFile(target, []byte("my notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(service.Catalog().Journal().dir, fileKey(caller.Session)+activitySuffix), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadTo(t.Context(), caller, "gdrive", "a.md", "notes.md"); err == nil {
		t.Fatal("a copy whose entry could not be written succeeded")
	}
	if raw, err := os.ReadFile(target); err != nil || string(raw) != "my notes" {
		t.Fatalf("target = %q, %v, want the notes it held", raw, err)
	}
	entries, err := os.ReadDir(caller.Worktree)
	if err != nil || len(entries) != 1 {
		t.Fatalf("worktree holds %v, %v, want the notes alone", entries, err)
	}
}

func TestOnlyAServiceThatKnowsTheLiveSessionsPrunes(t *testing.T) {
	fake, service, caller := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	journal := service.Catalog().Journal()
	if err := os.MkdirAll(journal.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-JournalRetention - time.Hour)
	stale := filepath.Join(journal.dir, fileKey("gone")+writesSuffix)
	if err := os.WriteFile(stale, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Read(t.Context(), caller, "gdrive", "a.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("a service blind to the live sessions pruned: %v", err)
	}
	if _, err := service.Tracking(tree{"s1": ""}).Read(t.Context(), caller, "gdrive", "a.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("the files of a session gone and idle were kept")
	}
}

type tree map[string]string

func (d tree) Held() []Held {
	held := make([]Held, 0, len(d))
	for name, parent := range d {
		held = append(held, Held{Name: name, Incarnation: name, Parent: parent})
	}
	return held
}

func sparseJournal(t *testing.T, journal Journal, session string, size int64) {
	t.Helper()
	if err := os.MkdirAll(journal.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(journal.dir, fileKey(session)+activitySuffix+".1")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

func TestAFloodingTreeIsRefusedWhileOtherTreesAndTheOperatorWork(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	directory := tree{"flood": "", "flood-a": "flood", "flood-b": "flood-a", "victim": ""}
	service = service.Tracking(directory)
	journal := service.Catalog().Journal()
	sparseJournal(t, journal, "flood-a", TreeQuotaBytes/2+1)
	sparseJournal(t, journal, "flood-b", TreeQuotaBytes/2+1)

	_, err := service.Read(t.Context(), Caller{Session: "flood-b", Incarnation: "flood-b", Worktree: t.TempDir()}, "gdrive", "a.md")
	quota, refused := errors.AsType[*TreeQuotaError](err)
	if !refused || quota.Tree != "flood" || !strings.Contains(err.Error(), "drive prune") {
		t.Fatalf("a flooder: err = %v, want a TreeQuotaError naming the tree flood and the prune verb", err)
	}
	if _, err := service.Read(t.Context(), Caller{Session: "victim", Incarnation: "victim", Worktree: t.TempDir()}, "gdrive", "a.md"); err != nil {
		t.Fatalf("another tree was refused: %v", err)
	}
	if _, err := service.Read(t.Context(), Caller{}, "gdrive", "a.md"); err != nil {
		t.Fatalf("the operator was refused: %v", err)
	}
}

func TestTheTotalCapPrunesTheSessionsGoneAtOnce(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	service = service.Tracking(tree{"victim": ""})
	journal := service.Catalog().Journal()
	for index := range 5 {
		sparseJournal(t, journal, "gone"+strconv.Itoa(index), JournalMaxBytes/4)
	}
	if _, err := service.Read(t.Context(), Caller{Session: "victim", Incarnation: "victim", Worktree: t.TempDir()}, "gdrive", "a.md"); err != nil {
		t.Fatalf("the victim was refused although the sessions gone could be pruned: %v", err)
	}
	usage, err := journal.Measure()
	if err != nil || usage.Total > JournalMaxBytes {
		t.Fatalf("usage = %d, %v, want the gone sessions pruned", usage.Total, err)
	}
	log, err := service.Log(Filter{Session: "", Incarnation: ""}, 0)
	if err != nil {
		t.Fatal(err)
	}
	pruned := slices.ContainsFunc(log.Entries, func(entry Entry) bool { return entry.Op == OpPrune && entry.Session == "" })
	if !pruned {
		t.Fatalf("journal = %+v, want an operator entry for the prune", log.Entries)
	}
}

func TestAFullJournalOfLiveTreesRefusesSessionsAndDeletesNothing(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	directory := make(tree)
	for index := range 5 {
		directory["t"+strconv.Itoa(index)] = ""
	}
	service = service.Tracking(directory)
	journal := service.Catalog().Journal()
	for session := range directory {
		sparseJournal(t, journal, session, JournalMaxBytes/4)
	}
	before, err := journal.Measure()
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Read(t.Context(), Caller{Session: "t0", Incarnation: "t0", Worktree: t.TempDir()}, "gdrive", "a.md")
	if !errors.Is(err, ErrJournalFull) || !strings.Contains(err.Error(), "drive usage") {
		t.Fatalf("err = %v, want ErrJournalFull naming drive usage", err)
	}
	after, err := journal.Measure()
	if err != nil || after.Total < before.Total {
		t.Fatalf("usage went from %d to %d, %v: something was deleted", before.Total, after.Total, err)
	}
	if _, err := service.Read(t.Context(), Caller{}, "gdrive", "a.md"); err != nil {
		t.Fatalf("the operator was refused: %v", err)
	}
}

func usageRig(t *testing.T) (Service, Journal) {
	t.Helper()
	_, service, _ := journalRig(t)
	service = service.Tracking(tree{"root": "", "child": "root"})
	journal := service.Catalog().Journal()
	sparseJournal(t, journal, "child", 1000)
	sparseJournal(t, journal, "root", 10)
	sparseJournal(t, journal, "ghost", 500)
	return service, journal
}

func TestUsageNamesEachSessionAndTree(t *testing.T) {
	service, _ := usageRig(t)
	report, err := service.Usage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if report.Trees["root"] != 1010 || report.Trees["unknown"] != 500 || report.Total != 1510 {
		t.Fatalf("report = %+v", report)
	}
	if report.Sessions[0].Session != "child" || report.Sessions[0].Tree != "root" || !strings.HasPrefix(report.Sessions[1].Session, "unknown") {
		t.Fatalf("sessions = %+v", report.Sessions)
	}
}

func TestAPruneRemovesItsTargetAloneAndIsJournaled(t *testing.T) {
	service, journal := usageRig(t)
	if _, operatorErr := service.PruneSession(t.Context(), ""); !errors.Is(operatorErr, ErrOperatorJournal) {
		t.Fatalf("a prune of the operator: err = %v", operatorErr)
	}
	if removal, err := service.PruneSession(t.Context(), "child"); err != nil || removal.Bytes != 1000 {
		t.Fatalf("PruneSession = %+v, %v", removal, err)
	}
	if removal, err := service.PruneGone(t.Context()); err != nil || removal.Bytes != 500 {
		t.Fatalf("PruneGone = %+v, %v", removal, err)
	}
	log, err := service.Log(Filter{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if prunes := countOp(log.Entries, OpPrune); prunes != 2 {
		t.Fatalf("journal holds %d prune entries, want 2: %+v", prunes, log.Entries)
	}
	if _, err := os.Stat(filepath.Join(journal.dir, fileKey("root")+activitySuffix+".1")); err != nil {
		t.Fatalf("a live session was pruned: %v", err)
	}
}

func countOp(entries []Entry, op Op) int {
	count := 0
	for index := range entries {
		if entries[index].Op == op {
			count++
		}
	}
	return count
}

type countingTree struct {
	tree

	calls *int
}

func (d countingTree) Held() []Held {
	*d.calls++
	return d.tree.Held()
}

func TestAnOperationReadsTheSessionsOnceForItsAccounting(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	sessions := make(tree)
	for index := range 300 {
		sessions["s"+strconv.Itoa(index)] = ""
	}
	sessions["worker"] = "s0"
	calls := 0
	service = service.Tracking(countingTree{tree: sessions, calls: &calls})
	if _, err := service.Read(t.Context(), Caller{Session: "worker", Incarnation: "worker", Worktree: t.TempDir()}, "gdrive", "a.md"); err != nil {
		t.Fatal(err)
	}
	if calls > 3 {
		t.Fatalf("one read asked for the sessions %d times, want a constant", calls)
	}
}

func TestACycleCannotSplitTheQuotaOfATree(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	service = service.Tracking(tree{"a": "b", "b": "a"})
	journal := service.Catalog().Journal()
	sparseJournal(t, journal, "a", TreeQuotaBytes/2+1)
	sparseJournal(t, journal, "b", TreeQuotaBytes/2+1)
	for _, session := range []string{"a", "b"} {
		_, err := service.Read(t.Context(), Caller{Session: session, Incarnation: session, Worktree: t.TempDir()}, "gdrive", "a.md")
		if quota, refused := errors.AsType[*TreeQuotaError](err); !refused || quota.Tree != "a" {
			t.Fatalf("%s: err = %v, want the cycle refused as the tree a", session, err)
		}
	}
}

func TestTheSiblingsOfAGoneParentShareItsQuota(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	service = service.Tracking(tree{"worker-a": "closed", "worker-b": "closed"})
	journal := service.Catalog().Journal()
	sparseJournal(t, journal, "worker-a", TreeQuotaBytes/2+1)
	sparseJournal(t, journal, "worker-b", TreeQuotaBytes/2+1)
	sparseJournal(t, journal, "ghost", 10)
	for _, session := range []string{"worker-a", "worker-b"} {
		_, err := service.Read(t.Context(), Caller{Session: session, Incarnation: session, Worktree: t.TempDir()}, "gdrive", "a.md")
		if quota, refused := errors.AsType[*TreeQuotaError](err); !refused || quota.Tree != "closed (no longer held)" {
			t.Fatalf("%s: err = %v, want the tree of the gone parent closed refused", session, err)
		}
	}
	report, err := service.Usage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if report.Trees["closed (no longer held)"] <= TreeQuotaBytes || report.Trees["unknown"] != 10 {
		t.Fatalf("trees = %v, want the gone parent marked and the ghost unknown", report.Trees)
	}
}

type heldSessions struct {
	held *[]Held
}

func (d heldSessions) Held() []Held {
	return slices.Clone(*d.held)
}

func TestAReusedNameNeverInheritsTheTreeNorTheQuotaOfItsPredecessor(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	held := []Held{{Name: "lead", Incarnation: "inc_lead_1"}, {Name: "worker", Incarnation: "inc_worker", Parent: "lead"}}
	service = service.Tracking(heldSessions{held: &held})
	journal := service.Catalog().Journal()
	if _, err := service.Usage(t.Context()); err != nil {
		t.Fatal(err)
	}
	sparseJournal(t, journal, "inc_lead_1", TreeQuotaBytes/2+1)
	sparseJournal(t, journal, "inc_worker", TreeQuotaBytes/2+1)
	held = []Held{{Name: "lead", Incarnation: "inc_lead_2"}, {Name: "worker", Incarnation: "inc_worker", Parent: "lead"}}

	if _, err := service.Read(t.Context(), Caller{Session: "lead", Incarnation: "inc_lead_2", Worktree: t.TempDir()}, "gdrive", "a.md"); err != nil {
		t.Fatalf("a new session named lead inherited the old tree: %v", err)
	}
	_, err := service.Read(t.Context(), Caller{Session: "worker", Incarnation: "inc_worker", Worktree: t.TempDir()}, "gdrive", "a.md")
	if quota, refused := errors.AsType[*TreeQuotaError](err); !refused || quota.Tree != "lead (no longer held)" {
		t.Fatalf("the worker of the old lead: err = %v, want the old tree refused", err)
	}
	report, err := service.Usage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if report.Trees["lead"] > TreeQuotaBytes || report.Trees["lead (no longer held)"] <= TreeQuotaBytes {
		t.Fatalf("trees = %v, want the new lead apart from the old one", report.Trees)
	}
}

func TestAPruneByNameRemovesTheCurrentHolderAlone(t *testing.T) {
	_, service, _ := journalRig(t)
	held := []Held{{Name: "s1", Incarnation: "inc_now"}}
	service = service.Tracking(heldSessions{held: &held})
	journal := service.Catalog().Journal()
	sparseJournal(t, journal, "inc_before", 100)
	sparseJournal(t, journal, "inc_now", 10)
	removal, err := service.PruneSession(t.Context(), "s1")
	if err != nil || removal.Bytes != 10 {
		t.Fatalf("PruneSession = %+v, %v, want the current holder's 10 bytes", removal, err)
	}
	if _, err := os.Stat(filepath.Join(journal.dir, fileKey("inc_before")+activitySuffix+".1")); err != nil {
		t.Fatalf("the earlier holder's journal was removed: %v", err)
	}
	if _, err := service.PruneSession(t.Context(), "nobody"); err == nil {
		t.Fatal("a prune of a name the daemon does not hold succeeded")
	}
}

func TestASessionWithoutAnIdentityReachesNoDrive(t *testing.T) {
	fake, service, _ := journalRig(t)
	fake.Put(t, "gdrive", "a.md", "x")
	if _, err := service.Read(t.Context(), Caller{Session: "s1", Worktree: t.TempDir()}, "gdrive", "a.md"); !errors.Is(err, ErrNoIncarnation) {
		t.Fatalf("err = %v, want ErrNoIncarnation", err)
	}
}
