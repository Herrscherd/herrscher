package skillcmd

import (
	"os"
	"testing"
)

func TestASystemErrorOnTheLibraryIsSaidWithoutThePath(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if err := os.Chmod(b.root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(b.root, 0o700); err != nil {
			t.Error(err)
		}
	})
	want := "the skill library could not be read or written; the cause is in the daemon's log"
	for _, args := range [][]string{
		{"proposals"},
		{"proposals", "notes"},
		{"show", "notes"},
		{"list"},
		{"propose", "notes", "--body=" + markdown("notes", "two")},
	} {
		if _, err := b.run(t, alice, args[0], args[1:]...); err == nil || err.Error() != want {
			t.Errorf("%v as a member = %v, want %q", args, err, want)
		}
		if args[0] == "propose" {
			continue
		}
		if _, err := b.run(t, opsSession, args[0], args[1:]...); err == nil || err.Error() != want {
			t.Errorf("%v as the operator = %v, want %q", args, err, want)
		}
	}
}

func TestWhatWasTypedComesBackEscapedInARefusal(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	const typed = "\x1b[2J"
	for _, args := range [][]string{
		{"show", typed},
		{"proposal", "notes", typed},
		{"accept", "notes", typed},
		{"revert", "notes", "--to=" + typed},
		{"proposal", "notes", "1", "--file=" + typed},
	} {
		_, err := b.run(t, alice, args[0], args[1:]...)
		if err == nil {
			t.Fatalf("%q was accepted", args)
		}
		assertPrintable(t, args[0], err.Error())
	}
}
