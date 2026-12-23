package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const uiAbsentRevision = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

type uiPrefsEnvelope struct {
	Revision string          `json:"revision"`
	Profile  json.RawMessage `json:"profile"`
}

func uiPrefsGet(ctx context.Context, t *testing.T, profiles *uiProfiles) uiPrefsEnvelope {
	t.Helper()
	res, err := profiles.get(ctx, contracts.Input{Args: map[string]string{uiRevisionParam: "true"}})
	if err != nil {
		t.Fatalf("get --revision = %v", err)
	}
	var envelope uiPrefsEnvelope
	text, isText := renderedOK(res, true)
	if !isText {
		t.Fatalf("get --revision carries %T, want text", res.Data())
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("get --revision printed %q, not the envelope: %v", text, err)
	}
	return envelope
}

func uiPrefsSet(ctx context.Context, profiles *uiProfiles, profile string, ifRevision *string) (contracts.Result, error) {
	args := map[string]string{uiProfileParam: profile}
	if ifRevision != nil {
		args[uiIfRevisionParam] = *ifRevision
	}
	return profiles.set(ctx, contracts.Input{Args: args})
}

func uiPrefsRevisionOf(t *testing.T, res contracts.Result) string {
	t.Helper()
	revision, ok := renderedOK(res, false)
	if !ok {
		t.Fatalf("set carries %T, want the revision as text", res.Data())
	}
	return revision
}

func uiPrefsRef(revision string) *string {
	return &revision
}

func TestUIPrefsRevisionIsStableForTheSameContent(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	first, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil)
	if err != nil {
		t.Fatalf("set = %v", err)
	}
	second, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil)
	if err != nil {
		t.Fatalf("second set = %v", err)
	}
	revision := uiPrefsRevisionOf(t, first)
	if again := uiPrefsRevisionOf(t, second); again != revision {
		t.Fatalf("the same content gives revisions %s then %s, want one", revision, again)
	}
	if got := uiPrefsGet(alex, t, profiles).Revision; got != revision {
		t.Fatalf("get gives revision %s, want the one set returned, %s", got, revision)
	}
}

func TestUIPrefsRevisionChangesWithTheContent(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	first, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil)
	if err != nil {
		t.Fatalf("set = %v", err)
	}
	second, err := uiPrefsSet(alex, profiles, `{"theme":"light"}`, nil)
	if err != nil {
		t.Fatalf("set = %v", err)
	}
	if uiPrefsRevisionOf(t, first) == uiPrefsRevisionOf(t, second) {
		t.Fatal("two different profiles share a revision")
	}
}

func TestUIPrefsSetWithTheCurrentRevisionSucceedsAndReturnsTheNewOne(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	current := uiPrefsGet(alex, t, profiles).Revision
	res, err := uiPrefsSet(alex, profiles, `{"theme":"light"}`, uiPrefsRef(current))
	if err != nil {
		t.Fatalf("set with the current revision = %v", err)
	}
	next := uiPrefsRevisionOf(t, res)
	if next == current {
		t.Fatal("set returned the revision it replaced")
	}
	if got := uiPrefsGet(alex, t, profiles); got.Revision != next || string(got.Profile) != `{"theme":"light"}` {
		t.Fatalf("get after set = %+v, want the new profile and revision %s", got, next)
	}
}

func TestUIPrefsSetWithAStaleRevisionIsRefusedAndLeavesTheFileIntact(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	stale := uiPrefsGet(alex, t, profiles).Revision
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"light"}`, nil); err != nil {
		t.Fatalf("the other window's set = %v", err)
	}
	_, err := uiPrefsSet(alex, profiles, `{"theme":"sepia"}`, uiPrefsRef(stale))
	if !errors.Is(err, errUIProfileRevisionStale) {
		t.Fatalf("set with a stale revision = %v, want %v", err, errUIProfileRevisionStale)
	}
	if got := uiProfileOf(alex, t, profiles); got != `{"theme":"light"}` {
		t.Fatalf("the refused set changed the profile to %q", got)
	}
}

func TestUIPrefsSetWithoutIfRevisionKeepsTheCurrentBehavior(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"light"}`, nil); err != nil {
		t.Fatalf("set without if-revision after another write = %v, want it to overwrite", err)
	}
	if got := uiProfileOf(alex, t, profiles); got != `{"theme":"light"}` {
		t.Fatalf("get = %q, want the profile saved without a guard", got)
	}
}

func TestUIPrefsGetWithoutRevisionPrintsTheBareProfile(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{ "theme" : "dark" }`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiProfileOf(alex, t, profiles); got != `{ "theme" : "dark" }` {
		t.Fatalf("get = %q, want the profile byte for byte, as before", got)
	}
}

func TestUIPrefsAbsentProfileHasADocumentedRevision(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	empty := sha256.Sum256(nil)
	if documented := hex.EncodeToString(empty[:]); documented != uiAbsentRevision {
		t.Fatalf("the documented absent revision is %s, want the sha256 of no bytes", uiAbsentRevision)
	}
	absent := uiPrefsGet(alex, t, profiles)
	if absent.Revision != uiAbsentRevision || string(absent.Profile) != "null" {
		t.Fatalf("get --revision on an absent profile = %+v, want revision %s and a null profile", absent, uiAbsentRevision)
	}
	res, err := profiles.get(alex, contracts.Input{Args: map[string]string{uiRevisionParam: "true"}})
	if err != nil {
		t.Fatalf("get --revision = %v", err)
	}
	envelope, isText := renderedOK(res, false)
	if !isText {
		t.Fatalf("get --revision carries %T, want text", res.Data())
	}
	if strings.Contains(envelope, "unreadable") {
		t.Fatalf("envelope %q of an absent profile carries unreadable", envelope)
	}
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, uiPrefsRef(uiAbsentRevision)); err != nil {
		t.Fatalf("the first set guarded by the absent revision = %v", err)
	}
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"light"}`, uiPrefsRef(uiAbsentRevision)); !errors.Is(err, errUIProfileRevisionStale) {
		t.Fatalf("a second set still guarded by the absent revision = %v, want a refusal", err)
	}
	if _, err := profiles.reset(alex, contracts.Input{}); err != nil {
		t.Fatalf("reset = %v", err)
	}
	if got := uiPrefsGet(alex, t, profiles).Revision; got != uiAbsentRevision {
		t.Fatalf("revision after reset = %s, want the absent revision", got)
	}
}

func TestUIPrefsGetWithRevisionEnvelopesTheStoredProfileVerbatim(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	envelope := uiPrefsGet(alex, t, profiles)
	if string(envelope.Profile) != `{"theme":"dark"}` {
		t.Fatalf("profile = %s, want it verbatim", envelope.Profile)
	}
	if len(envelope.Revision) != 2*sha256.Size {
		t.Fatalf("revision %q is not a sha256 in hex", envelope.Revision)
	}
}

func TestUIPrefsRacingSetsOnOneRevisionLetOnlyOneThrough(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	for round := range 50 {
		base := uiPrefsGet(alex, t, profiles).Revision
		start := make(chan struct{})
		errs := make([]error, 2)
		var writers sync.WaitGroup
		for writer := range errs {
			writers.Add(1)
			go func() {
				defer writers.Done()
				<-start
				_, errs[writer] = uiPrefsSet(alex, profiles, fmt.Sprintf(`{"writer":%d,"round":%d}`, writer, round), uiPrefsRef(base))
			}()
		}
		close(start)
		writers.Wait()
		accepted, refused := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				accepted++
			case errors.Is(err, errUIProfileRevisionStale):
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

func TestUIPrefsRefusalNeverCarriesTheProfile(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	const stored, attempted = "marker-stored-7f3a", "marker-attempted-9c1e"
	if _, err := uiPrefsSet(alex, profiles, `{"secret":"`+stored+`"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	_, err := uiPrefsSet(alex, profiles, `{"secret":"`+attempted+`"}`, uiPrefsRef("0"))
	if !errors.Is(err, errUIProfileRevisionStale) {
		t.Fatalf("set = %v, want the stale refusal", err)
	}
	for _, marker := range []string{stored, attempted} {
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("refusal = %q, want no profile in it", err.Error())
		}
		for _, language := range []i18n.Language{i18n.English, i18n.French} {
			localized := localizeHostError(newHostMessages(), clitext.NewMessages(), language, err)
			if localized == nil || strings.Contains(localized.Error(), marker) {
				t.Fatalf("refusal in %s = %v, want a message without the profile", language, localized)
			}
		}
		french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err).Error()
		if french == err.Error() || !strings.Contains(french, "relisez") {
			t.Fatalf("french refusal = %q, want the french catalogue text", french)
		}
	}
}

func TestUIPrefsFlagsAreDeclaredOnTheirVerbs(t *testing.T) {
	cmds := uiTestMounted(t, cli.NewRegistry(clitext.NewMessages()), t.TempDir(), nil)
	params := make(map[string][]string)
	for _, cmd := range cmds {
		for _, param := range cmd.Params {
			params[strings.Join(cmd.Path, " ")] = append(params[strings.Join(cmd.Path, " ")], param.Name)
		}
	}
	if !slices.Contains(params["ui prefs get"], uiRevisionParam) {
		t.Fatalf("ui prefs get params = %v, want %s", params["ui prefs get"], uiRevisionParam)
	}
	if !slices.Contains(params["ui prefs set"], uiIfRevisionParam) {
		t.Fatalf("ui prefs set params = %v, want %s", params["ui prefs set"], uiIfRevisionParam)
	}
	if !slices.Contains(params["ui prefs reset"], uiIfRevisionParam) {
		t.Fatalf("ui prefs reset params = %v, want %s", params["ui prefs reset"], uiIfRevisionParam)
	}
}

func TestUIPrefsResetWaitsForTheLock(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	profiles.mu.Lock()
	done := make(chan error, 1)
	go func() {
		_, err := profiles.reset(alex, contracts.Input{})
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

func TestUIPrefsGetWithRevisionMarksUnreadableBytes(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	garbage := []byte("not json {")
	if err = os.WriteFile(path, garbage, uiProfileFileMode); err != nil {
		t.Fatalf("write garbage = %v", err)
	}
	res, err := profiles.get(alex, contracts.Input{Args: map[string]string{uiRevisionParam: "true"}})
	if err != nil {
		t.Fatalf("get --revision on unreadable bytes = %v, want the envelope", err)
	}
	text, isText := renderedOK(res, false)
	if !isText {
		t.Fatalf("get --revision carries %T, want text", res.Data())
	}
	var envelope struct {
		Revision   string          `json:"revision"`
		Profile    json.RawMessage `json:"profile"`
		Unreadable bool            `json:"unreadable"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("envelope %q: %v", text, err)
	}
	if envelope.Revision != uiRevisionOf(garbage) {
		t.Fatalf("revision = %q, want the revision of the stored bytes", envelope.Revision)
	}
	if string(envelope.Profile) != "null" || !envelope.Unreadable {
		t.Fatalf("envelope = %s, want profile null and unreadable true", text)
	}
}

func TestUIPrefsGetWithRevisionOmitsUnreadableForAReadableProfile(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	res, err := profiles.get(alex, contracts.Input{Args: map[string]string{uiRevisionParam: "true"}})
	if err != nil {
		t.Fatalf("get --revision = %v", err)
	}
	text, isText := renderedOK(res, false)
	if !isText {
		t.Fatalf("get --revision carries %T, want text", res.Data())
	}
	if strings.Contains(text, "unreadable") {
		t.Fatalf("envelope %q carries unreadable for a readable profile", text)
	}
}

func uiPrefsReset(ctx context.Context, profiles *uiProfiles, ifRevision *string) error {
	args := make(map[string]string)
	if ifRevision != nil {
		args[uiIfRevisionParam] = *ifRevision
	}
	_, err := profiles.reset(ctx, contracts.Input{Args: args})
	return err
}

func TestUIPrefsResetWithIfRevisionRefusesAStaleRevision(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	const stored = `{"secret":"marker-reset-4b7e"}`
	if _, err := uiPrefsSet(alex, profiles, stored, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	err = uiPrefsReset(alex, profiles, uiPrefsRef("0"))
	if !errors.Is(err, errUIProfileRevisionStale) {
		t.Fatalf("reset = %v, want the stale refusal", err)
	}
	if strings.Contains(err.Error(), "marker-reset-4b7e") {
		t.Fatalf("refusal = %q, want no profile in it", err.Error())
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != stored {
		t.Fatalf("profile after refused reset = %q, %v; want it intact", kept, err)
	}
	if err := uiPrefsReset(alex, profiles, uiPrefsRef(uiRevisionOf(kept))); err != nil {
		t.Fatalf("reset with the current revision = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("profile after reset: %v, want it removed", err)
	}
}

func TestUIPrefsResetGuardRunsUnderTheLock(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := uiPrefsSet(alex, profiles, `{"theme":"dark"}`, nil); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatalf("pathOf = %v", err)
	}
	current := uiPrefsGet(alex, t, profiles).Revision
	const rewritten = `{"theme":"light"}`
	profiles.mu.Lock()
	release := sync.OnceFunc(profiles.mu.Unlock)
	defer release()
	done := make(chan error, 1)
	go func() {
		done <- uiPrefsReset(alex, profiles, uiPrefsRef(current))
	}()
	waitUntilParkedIn(t, "(*uiProfiles).reset", "sync.Mutex.Lock")
	if err = os.WriteFile(path, []byte(rewritten), uiProfileFileMode); err != nil {
		t.Fatalf("rewrite under the lock = %v", err)
	}
	release()
	if refused := <-done; !errors.Is(refused, errUIProfileRevisionStale) {
		t.Fatalf("reset = %v, want the stale refusal", refused)
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != rewritten {
		t.Fatalf("profile after the refused reset = %q, %v; want the rewritten bytes intact", kept, err)
	}
}

func waitUntilParkedIn(t *testing.T, frame, state string) {
	t.Helper()
	awaitSignal(t, pollEvery(t, time.Millisecond), fmt.Sprintf("a goroutine is parked in %s with state [%s]", frame, state), func() bool {
		return parkedIn(frame, state)
	})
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
