package forgecmd_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func retirementsOf(t *testing.T, st *state.State, wanted bool) forgecmd.Retirements {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	return forgecmd.Retirements{
		Messages: clitext.NewMessages(),
		Desk:     sessionforge.NewDesk(endNeeds(st)),
		Language: func() i18n.Language { return i18n.English },
		Wanted:   func(string) bool { return wanted },
		Log:      slog.New(slog.DiscardHandler),
	}
}

func frenchText(t *testing.T, key clitext.Key, params clitext.Params) string {
	t.Helper()
	text, err := clitext.NewMessages().Text(i18n.French, key, params)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestTheBranchesOfAMergedSessionAreDeletedAndToldInTheLanguageOfTheCaller(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	retire := retirementsOf(t, st, true).Plan(t.Context(), "alpha")
	if !localHasBranch(t, dir) {
		t.Fatal("the branch was deleted before the directory of the session was gone")
	}
	sessionforgetest.Git(t, dir, "checkout", "-q", "master")

	told := retire(clitext.WithCallerLanguage(t.Context(), "fr"))

	if localHasBranch(t, dir) {
		t.Fatalf("the merged branch is still there, told %q", told)
	}
	if want := frenchText(t, clitext.SessionEndLocalDeleted, clitext.Params{clitext.ParamBranch: "feat"}); !strings.Contains(told, want) {
		t.Fatalf("told %q, want %q in it", told, want)
	}
}

func TestTheBranchesOfASessionThatKeepsThemStay(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	retire := retirementsOf(t, st, false).Plan(t.Context(), "alpha")
	sessionforgetest.Git(t, dir, "checkout", "-q", "master")

	if told := retire(t.Context()); told != "" || !localHasBranch(t, dir) {
		t.Fatalf("told %q, want nothing told and the branch kept", told)
	}
}

func TestASessionWithoutAMergedPullRequestTellsNothing(t *testing.T) {
	st := sessionforgetest.StateWith(t, &state.Session{Dir: sessionforgetest.Clone(t)})
	if told := retirementsOf(t, st, true).Plan(t.Context(), sessionforgetest.Session)(t.Context()); told != "" {
		t.Fatalf("told %q, want nothing", told)
	}
}

func TestBranchesThatCannotBeDeletedAreToldOnceTheSessionIsClosed(t *testing.T) {
	dir, st, _ := mergedFeatureFixture(t)
	sessionforgetest.Commit(t, dir, "local only\n")

	told := retirementsOf(t, st, true).Plan(t.Context(), "alpha")(t.Context())

	want := englishText(t, clitext.SessionCloseRetireRefused, clitext.Params{clitext.ParamName: "alpha"})
	if !strings.Contains(told, want) || !localHasBranch(t, dir) {
		t.Fatalf("told %q, want %q and the branch kept", told, want)
	}
}
