package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const carryDir = "/work/carry"

type carryFixture struct {
	t        *testing.T
	store    *state.State
	messages *clitext.Messages
	from     conversation.Store
	to       conversation.Store
}

func newCarryFixture(t *testing.T, sess state.Session, lines ...string) carryFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)

	root := accounts.DefaultRoot(home)
	accountsStore := accounts.Store{Root: root}
	for _, name := range []string{"perso", "pro"} {
		if _, err := accountsStore.Create(backendfixture.Kind, contracts.ProfileName(name)); err != nil {
			t.Fatal(err)
		}
	}
	_, fromDir, err := accountsStore.Resolve("perso", backendfixture.Kind)
	if err != nil {
		t.Fatal(err)
	}
	_, toDir, err := accountsStore.Resolve("pro", backendfixture.Kind)
	if err != nil {
		t.Fatal(err)
	}
	from := conversation.Store{Backend: backendfixture.Kind, Profile: fromDir}
	if len(lines) > 0 {
		writeCarryTranscript(t, from, sess.Dir, sess.ResumeToken, lines...)
	}

	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	st.Sessions = append(st.Sessions, sess)
	return carryFixture{
		t:        t,
		store:    st,
		messages: clitext.NewMessages(),
		from:     from,
		to:       conversation.Store{Backend: backendfixture.Kind, Profile: toDir},
	}
}

func writeCarryTranscript(t *testing.T, s conversation.Store, dir, token string, lines ...string) {
	t.Helper()
	path, err := s.TranscriptPath(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func carrySession(host string) state.Session {
	return state.Session{Name: "alpha", Vendor: backendfixture.Kind, Account: "perso", ResumeToken: "tok", Dir: carryDir, Host: host}
}

func threeMessages() []string {
	return []string{`{"uuid":"a","sessionId":"tok"}`, `{"uuid":"b","sessionId":"tok"}`}
}

func localEnds(messages *clitext.Messages) accountEndOf {
	return func(sess state.Session) (accountEnd, error) {
		return localAccounts{messages: messages, vendor: sess.Vendor, dir: seedBackendDir(sess)}, nil
	}
}

func (f carryFixture) run(inTurn bool) (string, error) {
	return setSessionAccount(context.Background(), clitext.NewMessages(), i18n.French, f.store, idleClaim(inTurn), localEnds(f.messages), "alpha", "pro", false)
}

func (f carryFixture) runWith(end accountEnd) (string, error) {
	ends := func(state.Session) (accountEnd, error) { return end, nil }
	return setSessionAccount(context.Background(), clitext.NewMessages(), i18n.French, f.store, idleClaim(false), ends, "alpha", "pro", false)
}

type fakeEnd struct {
	checkErr  error
	carryErr  error
	carried   string
	checked   []string
	carries   []string
	copies    []string
	uncarried []string
}

func (e *fakeEnd) check(_ context.Context, profile string) error {
	e.checked = append(e.checked, profile)
	return e.checkErr
}

func (e *fakeEnd) carry(_ context.Context, from, to, token, copyToken string) (string, error) {
	e.carries = append(e.carries, from+">"+to+":"+token)
	e.copies = append(e.copies, copyToken)
	return e.carried, e.carryErr
}

func (e *fakeEnd) uncarry(_ context.Context, profile, token string) error {
	e.uncarried = append(e.uncarried, profile+":"+token)
	return nil
}

func (f carryFixture) session() state.Session {
	sess, ok := findSession(f.store, "alpha")
	if !ok {
		f.t.Fatal("session alpha vanished")
	}
	return sess
}

func TestSetAccountCarriesTheConversationToTheOtherProfile(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)

	if _, err := f.run(false); err != nil {
		t.Fatalf("set-account = %v", err)
	}
	sess := f.session()
	if sess.Account != "pro" || sess.ResumeToken == "" || sess.ResumeToken == "tok" {
		t.Fatalf("session = account %q token %q; want pro with a carried token", sess.Account, sess.ResumeToken)
	}
	if position, err := f.to.Position(carryDir, sess.ResumeToken); err != nil || position != "b" {
		t.Fatalf("carried conversation ends at %q, %v; want b", position, err)
	}
	if position, err := f.from.Position(carryDir, "tok"); err != nil || position != "b" {
		t.Fatalf("source conversation must stay whole, got %q, %v", position, err)
	}
}

func TestSetAccountWithoutMessagesClearsTheTokenWithoutACopy(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), `{"type":"attachment"}`)

	if _, err := f.run(false); err != nil {
		t.Fatalf("set-account = %v", err)
	}
	sess := f.session()
	if sess.Account != "pro" || sess.ResumeToken != "" {
		t.Fatalf("session = account %q token %q; want pro and no token", sess.Account, sess.ResumeToken)
	}
}

func TestSetAccountOnAnotherMachineRecordsTheTokenTheRemoteCopyReturned(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	end := &fakeEnd{carried: "remote-tok"}

	if _, err := f.runWith(end); err != nil {
		t.Fatalf("set-account = %v", err)
	}
	if sess := f.session(); sess.Account != "pro" || sess.ResumeToken != "remote-tok" {
		t.Fatalf("session = account %q token %q; want pro with the remote token", sess.Account, sess.ResumeToken)
	}
	if want := []string{"perso>pro:tok"}; !slices.Equal(end.carries, want) {
		t.Fatalf("carries = %v, want %v", end.carries, want)
	}
	if len(end.copies) != 1 || end.copies[0] == "" {
		t.Fatalf("the copy must be named by a token the caller chose, got %v", end.copies)
	}
	if len(end.uncarried) != 0 {
		t.Fatalf("a copy that was recorded must not be undone: %v", end.uncarried)
	}
}

func TestSetAccountOnAnotherMachineRefusesAProfileAbsentThere(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	end := &fakeEnd{checkErr: errRemoteProfileAbsent}

	_, err := f.runWith(end)
	if !errors.Is(err, errRemoteProfileAbsent) {
		t.Fatalf("err = %v, want errRemoteProfileAbsent", err)
	}
	if len(end.carries) != 0 {
		t.Fatalf("no copy may start for a profile the other machine lacks: %v", end.carries)
	}
	if sess := f.session(); sess.Account != "perso" || sess.ResumeToken != "tok" {
		t.Fatalf("a refused change must leave the session as it was: %+v", sess)
	}
}

func TestSetAccountOnAnotherMachineLeavesTheSessionWhenTheHostFails(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	end := &fakeEnd{carryErr: errRemoteAccount}

	_, err := f.runWith(end)
	if !errors.Is(err, errRemoteAccount) {
		t.Fatalf("err = %v, want errRemoteAccount", err)
	}
	if want := []string{"pro:" + end.copies[0]}; !slices.Equal(end.uncarried, want) {
		t.Fatalf("uncarried = %v, want %v: a lost reply must be undone under the token the caller sent", end.uncarried, want)
	}
	if sess := f.session(); sess.Account != "perso" || sess.ResumeToken != "tok" {
		t.Fatalf("a failed remote copy must leave the session as it was: %+v", sess)
	}
}

func TestSetAccountNeverUndoesACopyWhoseTokenWasTaken(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	end := &fakeEnd{carryErr: fmt.Errorf("%w: taken", conversation.ErrTokenTaken)}

	if _, err := f.runWith(end); !errors.Is(err, conversation.ErrTokenTaken) {
		t.Fatalf("err = %v, want ErrTokenTaken", err)
	}
	if len(end.uncarried) != 0 {
		t.Fatalf("uncarried = %v: an undo under a taken token would delete another conversation", end.uncarried)
	}
}

func TestSetAccountOnAnotherMachineUndoesTheCopyWhenTheSaveFails(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.store = state.NewState(filepath.Join(blocker, "state.json"))
	f.store.Sessions = append(f.store.Sessions, carrySession("box"))
	end := &fakeEnd{carried: "remote-tok"}

	if _, err := f.runWith(end); err == nil {
		t.Fatal("a session that cannot be saved must be reported")
	}
	if want := []string{"pro:" + end.copies[0]}; !slices.Equal(end.uncarried, want) {
		t.Fatalf("uncarried = %v, want %v: the remote copy must be undone when recording fails", end.uncarried, want)
	}
}

func TestSetAccountRefusesWhileTheSessionIsInATurn(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)

	_, err := f.run(true)
	if !errors.Is(err, manager.ErrSessionInTurn) {
		t.Fatalf("err = %v, want manager.ErrSessionInTurn", err)
	}
	if sess := f.session(); sess.Account != "perso" || sess.ResumeToken != "tok" {
		t.Fatalf("a refused change must leave the session as it was: %+v", sess)
	}
}

func TestSetAccountRefusesAConversationTheBackendCannotRead(t *testing.T) {
	sess := carrySession("")
	sess.ResumeToken = "unknown"
	f := newCarryFixture(t, sess)

	_, err := f.run(false)
	if !errors.Is(err, errConversationAccount) {
		t.Fatalf("err = %v, want errConversationAccount", err)
	}
	if got := f.session(); got.Account != "perso" || got.ResumeToken != "unknown" {
		t.Fatalf("a refused change must leave the session as it was: %+v", got)
	}
}

func TestSetAccountFailedCopyLeavesTheSessionAsItWas(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	blocked, err := f.to.TranscriptPath(carryDir, "probe")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Dir(blocked)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Dir(blocked), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := f.run(false); err == nil {
		t.Fatal("a copy that cannot be written must be reported")
	}
	if sess := f.session(); sess.Account != "perso" || sess.ResumeToken != "tok" {
		t.Fatalf("a failed copy must leave the session as it was: %+v", sess)
	}
}

func TestSetAccountDiscardsTheCopyWhenTheSaveFails(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.store = state.NewState(filepath.Join(blocker, "state.json"))
	f.store.Sessions = append(f.store.Sessions, carrySession(""))

	if _, err := f.run(false); err == nil {
		t.Fatal("a session that cannot be saved must be reported")
	}
	if sess := f.session(); sess.Account != "perso" || sess.ResumeToken != "tok" {
		t.Fatalf("a failed save must leave the session as it was: %+v", sess)
	}
	probe, err := f.to.TranscriptPath(carryDir, "probe")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(probe))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("the copy of a failed change must be discarded, %d transcript(s) left", len(entries))
	}
}

func idleClaim(busy bool) turnClaim {
	return func(string) (func(), bool) { return func() {}, !busy }
}

func TestRemoteAccountFaultsReachTheSessionAsTheirOwnRefusal(t *testing.T) {
	transport := errors.New("ssh: connect to host box: no route")
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"profile absent on the other machine", fmt.Errorf("carry: %w", sessionmove.ErrProfileUnavailable), errRemoteProfileAbsent},
		{"other machine unreachable", transport, errRemoteAccount},
	} {
		if err := remoteAccountFault(tc.err); !errors.Is(err, tc.want) {
			t.Fatalf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := remoteAccountFault(nil); err != nil {
		t.Fatalf("no fault must stay no fault: %v", err)
	}
}
