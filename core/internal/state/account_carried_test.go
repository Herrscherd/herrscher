package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetAccountCarriedSetsTheAccountAndTheCarriedToken(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Vendor: "banyan", Account: "perso", ResumeToken: "old"})

	ok, err := st.SetAccountCarried("alpha", accountRecordOf(st.Sessions[0]), "pro", "carried")
	if err != nil || !ok {
		t.Fatalf("SetAccountCarried = %v, %v; want found", ok, err)
	}
	sess := st.Sessions[0]
	if sess.Account != "pro" || sess.ResumeToken != "carried" {
		t.Fatalf("session = account %q token %q; want pro carried", sess.Account, sess.ResumeToken)
	}
}

func TestSetAccountCarriedDropsTheInterruptedTurnOfTheConversationItLeaves(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Vendor: "banyan", Account: "perso", ResumeToken: "old", InterruptedTurn: "turn-7"})

	if _, err := st.SetAccountCarried("alpha", accountRecordOf(st.Sessions[0]), "pro", "carried"); err != nil {
		t.Fatal(err)
	}
	if got := st.Sessions[0].InterruptedTurn; got != "" {
		t.Fatalf("InterruptedTurn = %q; the carried conversation must not keep the mark of the one it left", got)
	}
}

func TestSetAccountCarriedReportsAnUnknownSession(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	ok, err := st.SetAccountCarried("ghost", AccountRecord{}, "pro", "carried")
	if err != nil || ok {
		t.Fatalf("SetAccountCarried = %v, %v; want not found without error", ok, err)
	}
}

func TestSetAccountCarriedRestoresTheSessionWhenTheSaveFails(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := NewState(filepath.Join(blocker, "state.json"))
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Vendor: "banyan", Account: "perso", ResumeToken: "old"})

	ok, err := st.SetAccountCarried("alpha", accountRecordOf(st.Sessions[0]), "pro", "carried")
	if !ok || err == nil {
		t.Fatalf("SetAccountCarried = %v, %v; want found with a persistence error", ok, err)
	}
	sess := st.Sessions[0]
	if sess.Account != "perso" || sess.ResumeToken != "old" {
		t.Fatalf("session = account %q token %q; a failed save must restore perso old", sess.Account, sess.ResumeToken)
	}
}

func accountRecordOf(sess Session) AccountRecord {
	return AccountRecord{Host: sess.Host, Account: sess.Account, ResumeToken: sess.ResumeToken}
}
