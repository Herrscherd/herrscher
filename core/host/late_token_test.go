package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestALateTurnEndOnTheOldAccountDoesNotRewriteTheCarriedToken(t *testing.T) {
	h, st := newMarkHub(t, t.TempDir(), state.Session{Person: authz.LocalPersonID, Name: "main", Vendor: "banyan", Account: "perso", ResumeToken: "old"})
	origin, _ := st.FindSession("main")
	sink := h.liveSink(context.Background(), origin)
	if _, err := st.SetAccountCarried("main", state.AccountRecordOf(origin), "pro", "carried"); err != nil {
		t.Fatal(err)
	}

	sink.TurnFinished("turn-1", "late-old")
	sink.Resume("late-old")

	if got, _ := st.FindSession("main"); got.ResumeToken != "carried" {
		t.Fatalf("ResumeToken = %q; a turn that ended on the old account must not rewrite the carried token", got.ResumeToken)
	}
}

func TestALateTurnEndOnTheSameRunStillKeepsItsToken(t *testing.T) {
	h, st := newMarkHub(t, t.TempDir(), state.Session{Person: authz.LocalPersonID, Name: "main", Vendor: "banyan", Account: "perso", ResumeToken: "old"})
	origin, _ := st.FindSession("main")
	sink := h.liveSink(context.Background(), origin)

	sink.Resume("fresh")

	if got, _ := st.FindSession("main"); got.ResumeToken != "fresh" {
		t.Fatalf("ResumeToken = %q; a turn on the unchanged run must keep its token", got.ResumeToken)
	}
}
