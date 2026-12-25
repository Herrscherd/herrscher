package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const absentRevision = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func save(ctx context.Context, t *testing.T, profiles *Profiles, profile string) {
	t.Helper()
	if err := profiles.Set(ctx, Content(profile), Expected{}); err != nil {
		t.Fatalf("set = %v", err)
	}
}

func read(ctx context.Context, t *testing.T, profiles *Profiles) Content {
	t.Helper()
	profile, err := profiles.Get(ctx)
	if err != nil {
		t.Fatalf("get = %v", err)
	}
	return profile
}

func expecting(revision string) Expected { return Expected{Revision: revision, Given: true} }

func TestEachPersonKeepsTheirOwnInterfaceProfile(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	sam := caller("sam")
	if err := profiles.Set(alex, Content(`{"theme":"dark"}`), Expected{}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := string(read(alex, t, profiles)); got != `{"theme":"dark"}` {
		t.Fatalf("alex reads %q, want the profile alex saved", got)
	}
	if got := string(read(sam, t, profiles)); got != "" {
		t.Fatalf("sam reads %q, want no profile", got)
	}
	if err := profiles.Reset(alex, Expected{}); err != nil {
		t.Fatalf("reset = %v", err)
	}
	if got := string(read(alex, t, profiles)); got != "" {
		t.Fatalf("alex reads %q after reset, want no profile", got)
	}
	if err := profiles.Reset(alex, Expected{}); err != nil {
		t.Fatalf("a second reset = %v, want nil", err)
	}
}

func TestInterfaceProfilesRefuseWhatTheyCannotKeep(t *testing.T) {
	profiles := newTestProfiles(t)
	cases := []struct {
		name    string
		caller  string
		profile string
		want    error
	}{
		{"caller linked to no person", "chat:nobody", `{}`, ErrProfileNoPerson},
		{"not JSON", "chat:alex", `{theme`, ErrProfileNotJSON},
		{"too large", "chat:alex", `"` + strings.Repeat("a", profileMaxBytes) + `"`, ErrProfileTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := contracts.WithPrincipal(context.Background(), tc.caller)
			if err := profiles.Set(ctx, Content(tc.profile), Expected{}); !errors.Is(err, tc.want) {
				t.Fatalf("set = %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := profiles.Get(caller("nobody")); !errors.Is(err, ErrProfileNoPerson) {
		t.Fatalf("get by an unlinked caller = %v, want %v", err, ErrProfileNoPerson)
	}
}

func TestAnInterfaceProfileIsReadableByTheDaemonUserAlone(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	if err := profiles.Set(alex, Content(`{}`), Expected{}); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		path string
		want fs.FileMode
	}{{profiles.dir, 0o700}, {path, 0o600}} {
		info, err := os.Stat(check.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != check.want {
			t.Fatalf("%s mode = %o, want %o", check.path, got, check.want)
		}
	}
}

func TestInterfaceProfilesSweepTheStagingFilesAWriteLeftBehind(t *testing.T) {
	dir := t.TempDir()
	staging := filepath.Join(dir, ".616c6578.json.123456")
	if err := os.WriteFile(staging, []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(staging, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	NewProfiles(dir, linkedPerson)
	if _, err := os.Stat(staging); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("staging file still there: %v", err)
	}
}

func TestProfilesSetWithAStaleRevisionIsRefusedAndLeavesTheFileIntact(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	save(alex, t, profiles, `{"theme":"dark"}`)
	stale := read(alex, t, profiles).Revision()
	save(alex, t, profiles, `{"theme":"light"}`)
	err := profiles.Set(alex, Content(`{"theme":"sepia"}`), expecting(stale))
	if !errors.Is(err, ErrProfileStale) {
		t.Fatalf("set with a stale revision = %v, want %v", err, ErrProfileStale)
	}
	if got := string(read(alex, t, profiles)); got != `{"theme":"light"}` {
		t.Fatalf("the refused set changed the profile to %q", got)
	}
}

func TestProfilesSetWithoutIfRevisionKeepsTheCurrentBehavior(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	save(alex, t, profiles, `{"theme":"dark"}`)
	if err := profiles.Set(alex, Content(`{"theme":"light"}`), Expected{}); err != nil {
		t.Fatalf("set without if-revision after another write = %v, want it to overwrite", err)
	}
	if got := string(read(alex, t, profiles)); got != `{"theme":"light"}` {
		t.Fatalf("get = %q, want the profile saved without a guard", got)
	}
}

func TestProfilesRacingSetsOnOneRevisionLetOnlyOneThrough(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	for round := range 50 {
		base := read(alex, t, profiles).Revision()
		start := make(chan struct{})
		errs := make([]error, 2)
		var writers sync.WaitGroup
		for writer := range errs {
			writers.Add(1)
			go func() {
				defer writers.Done()
				<-start
				errs[writer] = profiles.Set(alex, Content(fmt.Sprintf(`{"writer":%d,"round":%d}`, writer, round)), expecting(base))
			}()
		}
		close(start)
		writers.Wait()
		accepted, refused := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				accepted++
			case errors.Is(err, ErrProfileStale):
				refused++
			default:
				t.Fatalf("round %d: set = %v", round, err)
			}
		}
		if accepted != 1 || refused != 1 {
			t.Fatalf("round %d: %d accepted and %d refused, want one of each", round, accepted, refused)
		}
	}
}

func TestProfilesRefusalNeverCarriesTheProfile(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	const stored, attempted = "marker-stored-7f3a", "marker-attempted-9c1e"
	save(alex, t, profiles, `{"secret":"`+stored+`"}`)
	err := profiles.Set(alex, Content(`{"secret":"`+attempted+`"}`), expecting("0"))
	if !errors.Is(err, ErrProfileStale) {
		t.Fatalf("set = %v, want the stale refusal", err)
	}
	for _, marker := range []string{stored, attempted} {
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("refusal = %q, want no profile in it", err.Error())
		}
		for _, language := range []i18n.Language{i18n.English, i18n.French} {
			text, keyed := clitext.NewMessages().ErrorText(language, err)
			if !keyed || strings.Contains(text, marker) {
				t.Fatalf("refusal in %s = %q, want a catalogue text without the profile", language, text)
			}
		}
	}
	if french, _ := clitext.NewMessages().ErrorText(i18n.French, err); !strings.Contains(french, "relisez") {
		t.Fatalf("french refusal = %q, want the french catalogue text", french)
	}
}

func TestProfilesResetWaitsForTheLock(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	save(alex, t, profiles, `{"theme":"dark"}`)
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	profiles.mu.Lock()
	done := make(chan error, 1)
	go func() {
		err := profiles.Reset(alex, Expected{})
		done <- err
	}()
	select {
	case err := <-done:
		profiles.mu.Unlock()
		t.Fatalf("reset finished while the profile lock was held: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	profiles.mu.Unlock()
	if err := <-done; err != nil {
		t.Fatalf("reset = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("profile after reset: %v, want it removed", err)
	}
}

func TestProfilesResetWithIfRevisionRefusesAStaleRevision(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	const stored = `{"secret":"marker-reset-4b7e"}`
	save(alex, t, profiles, stored)
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	err = profiles.Reset(alex, expecting("0"))
	if !errors.Is(err, ErrProfileStale) {
		t.Fatalf("reset = %v, want the stale refusal", err)
	}
	if strings.Contains(err.Error(), "marker-reset-4b7e") {
		t.Fatalf("refusal = %q, want no profile in it", err.Error())
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != stored {
		t.Fatalf("profile after refused reset = %q, %v; want it intact", kept, err)
	}
	if err := profiles.Reset(alex, expecting(Content(kept).Revision())); err != nil {
		t.Fatalf("reset with the current revision = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("profile after reset: %v, want it removed", err)
	}
}

func TestProfilesResetGuardRunsUnderTheLock(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	save(alex, t, profiles, `{"theme":"dark"}`)
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	current := read(alex, t, profiles).Revision()
	const rewritten = `{"theme":"light"}`
	profiles.mu.Lock()
	release := sync.OnceFunc(profiles.mu.Unlock)
	defer release()
	done := make(chan error, 1)
	go func() {
		done <- profiles.Reset(alex, expecting(current))
	}()
	waitUntilParkedIn(t, "(*Profiles).Reset", "sync.Mutex.Lock")
	if err = os.WriteFile(path, []byte(rewritten), fileMode); err != nil {
		t.Fatalf("rewrite under the lock = %v", err)
	}
	release()
	if refused := <-done; !errors.Is(refused, ErrProfileStale) {
		t.Fatalf("reset = %v, want the stale refusal", refused)
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != rewritten {
		t.Fatalf("profile after the refused reset = %q, %v; want the rewritten bytes intact", kept, err)
	}
}

func waitUntilParkedIn(t *testing.T, frame, state string) {
	t.Helper()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	deadline, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for !parkedIn(frame, state) {
		select {
		case <-ticker.C:
		case <-deadline.Done():
			t.Fatalf("no goroutine is parked in %s with state [%s]", frame, state)
		}
	}
}

func parkedIn(frame, state string) bool {
	buf := make([]byte, 64<<10)
	n := runtime.Stack(buf, true)
	for n == len(buf) {
		buf = make([]byte, 2*len(buf))
		n = runtime.Stack(buf, true)
	}
	for _, block := range strings.Split(string(buf[:n]), "\n\n") {
		if strings.Contains(block, frame) && strings.Contains(block, "["+state+"]") {
			return true
		}
	}
	return false
}

func TestTheRevisionOfAContentFollowsItsBytes(t *testing.T) {
	dark, light := Content(`{"theme":"dark"}`), Content(`{"theme":"light"}`)
	if dark.Revision() != slices.Clone(dark).Revision() {
		t.Fatal("the same content gives two revisions")
	}
	if dark.Revision() == light.Revision() {
		t.Fatal("two different contents share a revision")
	}
	if got := Content(nil).Revision(); got != absentRevision {
		t.Fatalf("the revision of an absent content is %s, want the documented %s", got, absentRevision)
	}
}

func TestTheRevisionOfAnAbsentProfileGuardsItsFirstWrite(t *testing.T) {
	profiles := newTestProfiles(t)
	alex := caller("alex")
	if err := profiles.Set(alex, Content(`{"theme":"dark"}`), expecting(absentRevision)); err != nil {
		t.Fatalf("the first set guarded by the absent revision = %v", err)
	}
	if err := profiles.Set(alex, Content(`{"theme":"light"}`), expecting(absentRevision)); !errors.Is(err, ErrProfileStale) {
		t.Fatalf("a second set still guarded by the absent revision = %v, want a refusal", err)
	}
	if err := profiles.Reset(alex, Expected{}); err != nil {
		t.Fatalf("reset = %v", err)
	}
	if got := read(alex, t, profiles).Revision(); got != absentRevision {
		t.Fatalf("revision after reset = %s, want the absent revision", got)
	}
}
