package oneshot

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

func TestASeedKeepsOnlyTheResumeTokensItIsGiven(t *testing.T) {
	var kept []string
	marks := Marks{Resume: func(token string) { kept = append(kept, token) }}
	marks.Finished("turn-1", "sid-1")
	marks.Finished("turn-2", "")
	marks.Interrupted("turn-3", "sid-3")
	marks.Interrupted("turn-4", "")
	if !slices.Equal(kept, []string{"sid-1", "sid-3"}) {
		t.Fatalf("kept %q, want the tokens given and nothing in place of an empty one", kept)
	}
}

func TestAFailedTurnWaitsForASignInUntilTheSessionWorksAgain(t *testing.T) {
	works := map[string]func(Marks){
		"another turn begins":    func(marks Marks) { marks.Opened(t.Context(), "turn-2", "again") },
		"another turn ends well": func(marks Marks) { marks.Finished("turn-2", "") },
	}
	for name, worksAgain := range works {
		t.Run(name, func(t *testing.T) {
			var waits signinwait.Failures
			marks := Marks{Session: "main", Waits: &waits}
			marks.Failed("turn-1")
			if oldest, waiting := waits.Oldest([]string{"main"}); !waiting || oldest != "main" {
				t.Fatalf("oldest = %q, %t after a failed turn, want main", oldest, waiting)
			}
			worksAgain(marks)
			if oldest, waiting := waits.Oldest([]string{"main"}); waiting {
				t.Fatalf("%q still waits once the session works again", oldest)
			}
		})
	}
}
