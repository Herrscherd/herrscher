package host

import (
	"slices"
	"testing"
)

func TestASeedKeepsOnlyTheResumeTokensItIsGiven(t *testing.T) {
	var kept []string
	marks := seedMarks{resume: func(token string) { kept = append(kept, token) }}
	marks.Finished("turn-1", "sid-1")
	marks.Finished("turn-2", "")
	marks.Interrupted("turn-3", "sid-3")
	marks.Interrupted("turn-4", "")
	if !slices.Equal(kept, []string{"sid-1", "sid-3"}) {
		t.Fatalf("kept %q, want the tokens given and nothing in place of an empty one", kept)
	}
}
