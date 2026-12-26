package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestALateTurnEndOnTheOldAccountDoesNotRewriteTheCarriedToken(t *testing.T) {
	h, st := newMarkHub(t, t.TempDir(), state.Session{Person: authz.LocalPersonID, Name: "main", Vendor: "banyan", Account: "perso", ResumeToken: "old"})
	origin, _ := st.FindSession("main")
	sink := h.liveSink(origin)
	if _, err := st.SetAccountCarried("main", state.AccountRecordOf(origin), "pro", "carried"); err != nil {
		t.Fatal(err)
	}

	sink.Marks.Finished("turn-1", "late-old")
	sink.Marks.Interrupted("turn-1", "late-old")

	if got, _ := st.FindSession("main"); got.ResumeToken != "carried" {
		t.Fatalf("ResumeToken = %q; a turn that ended on the old account must not rewrite the carried token", got.ResumeToken)
	}
}

func TestALateTurnEndOnTheSameRunStillKeepsItsToken(t *testing.T) {
	h, st := newMarkHub(t, t.TempDir(), state.Session{Person: authz.LocalPersonID, Name: "main", Vendor: "banyan", Account: "perso", ResumeToken: "old"})
	origin, _ := st.FindSession("main")
	sink := h.liveSink(origin)

	sink.Marks.Interrupted("turn-1", "fresh")

	if got, _ := st.FindSession("main"); got.ResumeToken != "fresh" {
		t.Fatalf("ResumeToken = %q; a turn on the unchanged run must keep its token", got.ResumeToken)
	}
}
