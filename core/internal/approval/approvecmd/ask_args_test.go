package approvecmd_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
)

func TestTheWordsOfAnAskNameTheCall(t *testing.T) {
	got := approvecmd.AskArgs("s1", approval.Request{Tool: "Bash", Subject: "git push"})
	want := []string{"approve", "ask", "--session", "s1", "--tool", "Bash", "--subject", "git push"}
	if !slices.Equal(got, want) {
		t.Fatalf("AskArgs = %q, want %q", got, want)
	}
}

func TestASubjectThatLooksLikeAFlagStaysASubject(t *testing.T) {
	got := approvecmd.AskArgs("s1", approval.Request{Tool: "Bash", Subject: "--force rm -rf /"})
	if last := got[len(got)-1]; last != "--subject=--force rm -rf /" {
		t.Fatalf("AskArgs ends with %q", last)
	}
}
