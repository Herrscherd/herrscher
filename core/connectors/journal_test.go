package connectors

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestTheJournalKeepsItsGenerationsAndReadsAcrossThem(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	padding := strings.Repeat("x", journalRotateBytes/2)
	for index := range 5 {
		entry := Entry{Time: time.Now(), Instance: "gdrive", Op: opRead, Outcome: OutcomeDone, Reason: padding}
		if index == 4 {
			entry.Agent = "a2"
		}
		if err := journal.Append(t.Context(), entry); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(generation(journal.operatorPath(), 2)); err != nil {
		t.Fatalf("no second generation: %v", err)
	}
	all, err := journal.Read(Filter{}, 0)
	if err != nil || len(all.Entries) != 5 {
		t.Fatalf("Read = %d entries, %v, want 5", len(all.Entries), err)
	}
	mine, err := journal.Read(Filter{Agent: "a2"}, 0)
	if err != nil || len(mine.Entries) != 1 {
		t.Fatalf("Read of a2 = %d entries, %v", len(mine.Entries), err)
	}
	last, err := journal.Read(Filter{}, 1)
	if err != nil || len(last.Entries) != 1 || last.Entries[0].Agent != "a2" {
		t.Fatalf("Read limit 1 = %+v, %v, want the newest", last, err)
	}
}

func TestTheJournalCountsTheLinesItCannotRead(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	if err := journal.Append(t.Context(), Entry{Time: time.Now(), Instance: "gdrive", Op: opRead, Outcome: OutcomeDone}); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(journal.operatorPath(), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, writeErr := file.WriteString("{torn\nnot json\n"); writeErr != nil {
		t.Fatal(writeErr)
	}
	if closeErr := file.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	log, err := journal.Read(Filter{}, 0)
	if err != nil || len(log.Entries) != 1 || log.Unreadable != 2 {
		t.Fatalf("Read = %+v, %v, want one entry and two unreadable lines", log, err)
	}
}

func TestASessionKeptRefusedCannotFlushTheJournal(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	start := time.Now()
	for index := range RefusalsPerWindow + 15 {
		entry := Entry{Time: start.Add(time.Duration(index) * time.Millisecond), Session: "noisy", Incarnation: "noisy", Instance: "gdrive", Op: opWrite, Outcome: OutcomeRefused}
		if err := journal.Append(t.Context(), entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := journal.Append(t.Context(), Entry{Time: start, Session: "quiet", Incarnation: "quiet", Instance: "gdrive", Op: opWrite, Outcome: OutcomeRefused}); err != nil {
		t.Fatal(err)
	}
	if err := journal.Append(t.Context(), Entry{Time: start.Add(Window + time.Second), Session: "noisy", Incarnation: "noisy", Instance: "gdrive", Op: opWrite, Outcome: OutcomeRefused}); err != nil {
		t.Fatal(err)
	}
	noisy, err := journal.Read(Filter{Session: "noisy", Incarnation: "noisy"}, 0)
	if err != nil || len(noisy.Entries) != RefusalsPerWindow+1 {
		t.Fatalf("noisy entries = %d, %v, want %d", len(noisy.Entries), err, RefusalsPerWindow+1)
	}
	if last := noisy.Entries[len(noisy.Entries)-1]; last.Suppressed != 15 {
		t.Fatalf("the first refusal of the next window says %d left out, want 15", last.Suppressed)
	}
	quiet, err := journal.Read(Filter{Session: "quiet", Incarnation: "quiet"}, 0)
	if err != nil || len(quiet.Entries) != 1 {
		t.Fatalf("another session's refusal was held back: %+v, %v", quiet, err)
	}
}

func TestNoListingOrReadPushesAWriteOutOfTheJournal(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	start := time.Now()
	if err := journal.Append(t.Context(), Entry{Time: start, Session: "s1", Incarnation: "s1", Instance: "gdrive", Path: "Neublox/report.md", Op: opWrite, Outcome: OutcomeDone}); err != nil {
		t.Fatal(err)
	}
	padding := strings.Repeat("x", journalRotateBytes/2)
	for index := range 2 * (JournalGenerations + 2) {
		entry := Entry{Time: start.Add(time.Duration(index+1) * time.Second), Instance: "gdrive", Op: opRead, Outcome: OutcomeDone, Reason: padding}
		if err := journal.Append(t.Context(), entry); err != nil {
			t.Fatal(err)
		}
	}
	log, err := journal.Read(Filter{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if first := log.Entries[0]; first.Op != opWrite || first.Path != "Neublox/report.md" {
		t.Fatalf("the oldest entry is %+v, want the write that every read rotated past", first)
	}
}

func TestEveryListingAndReadIsRecordedWhileOnlyEmptyEntriesAreCapped(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	start := time.Now()
	for index := range RefusalsPerWindow + 10 {
		at := start.Add(time.Duration(index) * time.Millisecond)
		for _, entry := range []Entry{
			{Time: at, Session: "s1", Incarnation: "s1", Instance: "gdrive", Path: "p" + strconv.Itoa(index), Op: opRead, Outcome: OutcomeDone},
			{Time: at, Session: "s1", Incarnation: "s1", Instance: "gdrive", Op: opWrite, Outcome: OutcomeUnsent},
		} {
			if err := journal.Append(t.Context(), entry); err != nil {
				t.Fatal(err)
			}
		}
	}
	log, err := journal.Read(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	reads, unsent := 0, 0
	for _, entry := range log.Entries {
		switch entry.Outcome {
		case OutcomeDone:
			reads++
		case OutcomeUnsent:
			unsent++
		case OutcomeRefused, OutcomeFailed, OutcomeRequested:
		}
	}
	if reads != RefusalsPerWindow+10 || unsent != RefusalsPerWindow {
		t.Fatalf("reads = %d, unsent writes = %d, want every read and %d unsent writes", reads, unsent, RefusalsPerWindow)
	}
	if _, err := os.Stat(filepath.Join(journal.dir, fileKey("s1")+writesSuffix)); err == nil {
		t.Fatal("an unsent write went to the file of the writes that reached the remote")
	}
}

func TestASessionOnlyEverRotatesItsOwnHistory(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	start := time.Now()
	if err := journal.Append(t.Context(), Entry{Time: start, Session: "quiet", Incarnation: "quiet", Instance: "gdrive", Path: "kept.md", Op: opRead, Outcome: OutcomeDone}); err != nil {
		t.Fatal(err)
	}
	padding := strings.Repeat("x", journalRotateBytes/2)
	for index := range 2 * (JournalGenerations + 2) {
		if err := journal.Append(t.Context(), Entry{Time: start.Add(time.Duration(index+1) * time.Second), Session: "noisy", Incarnation: "noisy", Instance: "gdrive", Op: opRead, Outcome: OutcomeDone, Reason: padding}); err != nil {
			t.Fatal(err)
		}
	}
	quiet, err := journal.Read(Filter{Session: "quiet", Incarnation: "quiet"}, 0)
	if err != nil || len(quiet.Entries) != 1 || quiet.Entries[0].Path != "kept.md" {
		t.Fatalf("quiet = %+v, %v, want its read kept", quiet, err)
	}
}

func TestASessionPastItsOperationCapIsRefusedBeforeRunning(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	now := time.Now()
	for range OperationsPerWindow {
		if err := journal.Reserve(t.Context(), "s1", now); err != nil {
			t.Fatal(err)
		}
	}
	if _, capped := errors.AsType[*OperationCapError](journal.Reserve(t.Context(), "s1", now)); !capped {
		t.Fatal("an operation past the cap was reserved")
	}
	if err := journal.Reserve(t.Context(), "s2", now); err != nil {
		t.Fatalf("another session was capped: %v", err)
	}
	if err := journal.Reserve(t.Context(), "", now); err != nil {
		t.Fatalf("the operator was capped: %v", err)
	}
	if err := journal.Reserve(t.Context(), "s1", now.Add(Window)); err != nil {
		t.Fatalf("the next window is still capped: %v", err)
	}
}

func TestTheSessionRatesForgetAnEndedWindow(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	start := time.Now()
	if err := journal.Reserve(t.Context(), "gone", start); err != nil {
		t.Fatal(err)
	}
	if err := journal.Reserve(t.Context(), "later", start.Add(Window+time.Second)); err != nil {
		t.Fatal(err)
	}
	rates, err := journal.loadRates()
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := rates["gone"]; kept || len(rates) != 1 {
		t.Fatalf("rates = %v, want the ended window of gone dropped", rates)
	}
}

func TestALimitedReadStopsBeforeTheOlderFiles(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	if err := os.MkdirAll(journal.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generation(journal.operatorPath(), 1), []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for index := range 3 {
		if err := journal.Append(t.Context(), Entry{Time: start.Add(time.Duration(index) * time.Second), Instance: "gdrive", Path: strconv.Itoa(index), Op: opRead, Outcome: OutcomeDone}); err != nil {
			t.Fatal(err)
		}
	}
	log, err := journal.Read(Filter{}, 2)
	if err != nil || len(log.Entries) != 2 || log.Entries[0].Path != "1" || log.Entries[1].Path != "2" || log.Unreadable != 0 {
		t.Fatalf("Read limit 2 = %+v, %v, want the two newest and no older file read", log, err)
	}
}

func (j Journal) operatorPath() string {
	return filepath.Join(j.dir, operatorFile+activitySuffix)
}

func touchJournal(t *testing.T, journal Journal, name string, at time.Time) {
	t.Helper()
	path := filepath.Join(journal.dir, name)
	if _, err := os.Stat(path); err != nil {
		if writeErr := os.WriteFile(path, []byte("{}\n"), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestPruningRemovesOnlyASessionGoneAndIdleAsAWhole(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	if err := os.MkdirAll(journal.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := now.Add(-JournalRetention - time.Hour)
	files := map[string]time.Time{
		fileKey("gone") + activitySuffix:        old,
		fileKey("gone") + writesSuffix:          old,
		fileKey("gone") + activitySuffix + ".1": old,
		fileKey("active") + activitySuffix:      now,
		fileKey("active") + writesSuffix:        old,
		fileKey("held") + writesSuffix:          old,
		operatorFile + activitySuffix:           old,
		operatorFile + writesSuffix:             old,
	}
	for name, at := range files {
		touchJournal(t, journal, name, at)
	}
	if err := journal.pruneFiles(now, []string{"held"}); err != nil {
		t.Fatal(err)
	}
	for name := range files {
		_, err := os.Stat(filepath.Join(journal.dir, name))
		if gone := strings.HasPrefix(name, fileKey("gone")); (err == nil) == gone {
			t.Errorf("%s kept = %v, want %v", name, err == nil, !gone)
		}
	}
}

func TestAClockJumpNeverRemovesTheFilesOfALiveSession(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	if err := os.MkdirAll(journal.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	touchJournal(t, journal, fileKey("s1")+writesSuffix, now)
	if err := journal.PruneWhenDue(t.Context(), now.Add(100*24*time.Hour), []string{"s1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(journal.dir, fileKey("s1")+writesSuffix)); err != nil {
		t.Fatalf("a forward clock jump removed a live session's writes: %v", err)
	}
}

func TestAReadFillsItsLimitFromEveryFile(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	now := time.Now()
	sessions := 70
	for index := range sessions {
		session := "s" + strconv.Itoa(index)
		at := now.Add(time.Duration(index-sessions) * time.Minute)
		if err := journal.Append(t.Context(), Entry{Time: at, Session: session, Incarnation: session, Instance: "gdrive", Path: session, Op: opRead, Outcome: OutcomeDone}); err != nil {
			t.Fatal(err)
		}
		touchJournal(t, journal, fileKey(session)+activitySuffix, at)
	}
	all, err := journal.Read(Filter{}, 0)
	if err != nil || len(all.Entries) != sessions {
		t.Fatalf("Read = %d entries, %v, want %d", len(all.Entries), err, sessions)
	}
	last, err := journal.Read(Filter{Instance: "gdrive"}, 3)
	if err != nil || len(last.Entries) != 3 || last.Entries[2].Path != "s69" || last.Entries[0].Path != "s67" {
		t.Fatalf("Read limit 3 = %+v, %v, want s67 to s69", last.Entries, err)
	}
}

func TestRotatedGenerationsWithoutACurrentFileAreRead(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	if err := os.MkdirAll(journal.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"time":"2026-11-28T10:00:00Z","incarnation":"s1","session":"s1","drive":"gdrive","path":"old.md","op":"read","outcome":"done"}` + "\n"
	for _, name := range []string{fileKey("s1") + activitySuffix + ".1", fileKey("s1") + writesSuffix + ".2"} {
		if err := os.WriteFile(filepath.Join(journal.dir, name), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, filter := range []Filter{{}, {Session: "s1", Incarnation: "s1"}} {
		log, err := journal.Read(filter, 0)
		if err != nil || len(log.Entries) != 2 {
			t.Fatalf("Read %+v = %+v, %v, want both rotated entries", filter, log.Entries, err)
		}
	}
}

func keyedInstance(name string) Instance {
	return Instance{Name: name, Kind: connectorstest.KindKeyed, Settings: map[string]string{"region": "eu"}}
}

func secretOf(t *testing.T, value string) map[string]contracts.ConnectorSecret {
	t.Helper()
	secret, err := contracts.NewConnectorSecret(value)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]contracts.ConnectorSecret{"secret": secret}
}

func TestAKeySecretStaysOutOfTheCatalogueAndReachesThePluginAlone(t *testing.T) {
	fake, service := fakeService(t)
	fake.Put(t, "r2", "a.md", "x")
	if err := service.Add(t.Context(), keyedInstance("r2"), secretOf(t, "s3cr/t+key=")); err != nil {
		t.Fatalf("Add: %v", err)
	}
	raw, err := os.ReadFile(service.Catalog().file())
	if err != nil || strings.Contains(string(raw), "s3cr/t") || !strings.Contains(string(raw), `"region": "eu"`) {
		t.Fatalf("drives.json = %s, %v, want the settings and never the secret", raw, err)
	}
	info, err := os.Stat(filepath.Join(service.Catalog().Dir(), secretsFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("secrets file mode = %v, %v, want 0600", info, err)
	}
	if _, runErr := service.Run(t.Context(), Caller{}, Request{Operation: "ls", Target: "r2"}); runErr != nil {
		t.Fatalf("ls: %v", runErr)
	}
	if lent := fake.Lent(); !slices.Equal(lent, []string{"s3cr/t+key="}) {
		t.Fatalf("the plugin was lent %q, want the secret once", lent)
	}
	if addErr := service.Add(t.Context(), keyedInstance("r2"), secretOf(t, "other")); addErr == nil {
		t.Fatal("a second instance of the same name was added")
	}
	if _, removeErr := service.Remove(t.Context(), "r2"); removeErr != nil {
		t.Fatal(removeErr)
	}
	stored, err := service.Catalog().loadSecrets()
	if err != nil || len(stored) != 0 {
		t.Fatalf("secrets after remove = %v, %v, want none", stored, err)
	}
}

func TestTheFilesOfTheDrivesBeforeTheConnectorsStillLoad(t *testing.T) {
	fake, service := fakeService(t)
	fake.Put(t, "r2", "a.md", "x")
	dir := service.Catalog().Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	catalogue := `{
  "version": 1,
  "drives": [
    {"name": "box", "kind": "linked", "folders": ["Neublox"], "default": "read", "agents": {"karamon": "write"}},
    {"name": "r2", "kind": "keyed", "default": "none", "settings": {"type": "s3", "provider": "Cloudflare"}}
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, "drives.json"), []byte(catalogue), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, secretsFile), []byte(`{"r2":"legacy-secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := service.Catalog().Load()
	if err != nil || len(all) != 2 || all[0].AccessOf("karamon") != AccessWrite || all[1].Settings["provider"] != "Cloudflare" {
		t.Fatalf("Load = %+v, %v, want both drives as written", all, err)
	}
	if _, runErr := service.Run(t.Context(), Caller{}, Request{Operation: "ls", Target: "r2"}); runErr != nil {
		t.Fatalf("ls: %v", runErr)
	}
	if lent := fake.Lent(); !slices.Equal(lent, []string{"legacy-secret"}) {
		t.Fatalf("the plugin was lent %q, want the secret of the earlier file", lent)
	}
	if addErr := service.Add(t.Context(), keyedInstance("s3"), secretOf(t, "fresh")); addErr != nil {
		t.Fatal(addErr)
	}
	raw, err := os.ReadFile(filepath.Join(dir, secretsFile))
	if err != nil || string(raw) != `{"r2":"legacy-secret","s3":"fresh"}` {
		t.Fatalf("secrets.json = %s, %v, want each secret alone as before", raw, err)
	}
}

func TestARemovalNeverLeavesAnInstanceWithoutItsSecret(t *testing.T) {
	_, service := fakeService(t)
	if err := service.Add(t.Context(), keyedInstance("s3"), secretOf(t, "secret")); err != nil {
		t.Fatal(err)
	}
	secrets := filepath.Join(service.Catalog().Dir(), secretsFile)
	if err := os.Remove(secrets); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(secrets, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Remove(t.Context(), "s3"); err == nil {
		t.Fatal("the removal reported no failure to forget the secret")
	}
	if _, err := service.Catalog().Find("s3"); err == nil {
		t.Fatal("the instance outlived a removal whose secret could not be forgotten")
	}
	if err := service.Add(t.Context(), keyedInstance("b"), secretOf(t, "secret")); err == nil {
		t.Fatal("an instance was added although its secret could not be written")
	}
	if all, err := service.Catalog().Load(); err != nil || len(all) != 0 {
		t.Fatalf("instances = %+v, %v, want none: an instance without its secret was recorded", all, err)
	}
}

func TestAnOrphanSecretIsReplacedByTheNextAdd(t *testing.T) {
	fake, service := fakeService(t)
	fake.Put(t, "s3", "a.md", "x")
	if err := service.Catalog().Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := service.Catalog().storeSecrets("s3", map[string]string{"secret": "stale"}, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := service.Add(t.Context(), keyedInstance("s3"), secretOf(t, "fresh")); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Run(t.Context(), Caller{}, Request{Operation: "ls", Target: "s3"}); err != nil {
		t.Fatalf("ls: %v", err)
	}
	if lent := fake.Lent(); !slices.Equal(lent, []string{"fresh"}) {
		t.Fatalf("the plugin was lent %q, want the fresh secret", lent)
	}
}

func TestAnAddKeepsOnlyTheSecretsItsKindStores(t *testing.T) {
	_, service := fakeService(t)
	err := service.Add(t.Context(), Instance{Name: "pd", Kind: connectorstest.KindTyped}, secretOf(t, "password"))
	if !errors.Is(err, ErrUndeclaredSecret) {
		t.Fatalf("Add with a sign in only secret = %v, want ErrUndeclaredSecret", err)
	}
	if _, err := os.Stat(filepath.Join(service.Catalog().Dir(), secretsFile)); err == nil {
		t.Fatal("a secret the kind never stores was written")
	}
}
