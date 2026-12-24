package host

import (
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASystemErrorOnTheLibraryIsSaidWithoutThePath(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	st := authzState(t, []state.Session{{Name: "ops", Person: authz.LocalPersonID}}, map[string]string{skillTestAlice: "member"})
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	root := skillLibraryRoot(st.Path())
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(root, 0o700); err != nil {
			t.Error(err)
		}
	})
	want := "the skill library could not be read or written; the cause is in the daemon's log"
	for _, args := range [][]string{
		{"skill", "proposals"},
		{"skill", "proposals", "notes"},
		{"skill", "show", "notes"},
		{"skill", "list"},
		{"skill", "propose", "notes", "--body=" + skillTestBody("notes", "two")},
	} {
		if _, err := skillTestRun(t, h, skillTestAlice, args...); err == nil || err.Error() != want {
			t.Errorf("%v as a member = %v, want %q", args, err, want)
		}
		if args[1] == "propose" {
			continue
		}
		if _, err := skillTestRunCtx(skillTestSessionCtx(t, "ops"), t, h, args...); err == nil || err.Error() != want {
			t.Errorf("%v as the operator = %v, want %q", args, err, want)
		}
	}
}

func TestWhatWasTypedComesBackEscapedInARefusal(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	const typed = "\x1b[2J"
	for _, args := range [][]string{
		{"skill", "show", typed},
		{"skill", "proposal", "notes", typed},
		{"skill", "accept", "notes", typed},
		{"skill", "revert", "notes", "--to=" + typed},
		{"skill", "proposal", "notes", "1", "--file=" + typed},
	} {
		_, err := skillTestRun(t, h, skillTestAlice, args...)
		if err == nil {
			t.Fatalf("%q was accepted", args)
		}
		assertPrintable(t, strings.Join(args[:2], " "), err.Error())
	}
}
