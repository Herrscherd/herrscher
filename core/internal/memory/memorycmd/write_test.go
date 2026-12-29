package memorycmd_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
)

func containsPath(shown string) bool { return strings.Contains(shown, ledgerPath) }

func TestRecordKeepsTheMemory(t *testing.T) {
	held := &plainMemory{}
	built := newRig(t, held)
	built.must(t, "record", "--key", "facts/a", "--kind", "decision", "--title", "First", "--body", "Because")
	if len(held.recorded) != 1 {
		t.Fatalf("recorded = %+v, want one memory", held.recorded)
	}
	node := held.recorded[0]
	if node.Key != "facts/a" || node.Kind != contractsmemory.KindDecision || node.Title != "First" || node.Body != "Because" {
		t.Fatalf("recorded = %+v", node)
	}
}

func TestRecordRefusesAKindThatIsNotOneOfAMemory(t *testing.T) {
	held := &plainMemory{}
	built := newRig(t, held)
	for lang, want := range map[i18n.Language]string{
		i18n.English: `unknown memory kind "skill"`,
		i18n.French:  "type de mémoire inconnu : « skill »",
	} {
		_, err := built.registry.Dispatch(t.Context(), []string{memorycmd.FamilyName, "record", "--key", "facts/a", "--kind", "skill"})
		if said, _ := clitext.NewMessages().ErrorText(lang, err); said != want {
			t.Fatalf("record = %q, want %q", said, want)
		}
	}
	if len(held.recorded) != 0 {
		t.Fatalf("recorded = %+v, want nothing", held.recorded)
	}
}

func TestUnlinkCutsTheLink(t *testing.T) {
	held := &plainMemory{}
	if got := newRig(t, held).must(t, "unlink", "--from", "facts/a", "--to", "facts/b"); got != "unlinked facts/a -> facts/b" {
		t.Fatalf("unlink = %q", got)
	}
	if held.unlinked != [2]string{"facts/a", "facts/b"} {
		t.Fatalf("unlinked = %v", held.unlinked)
	}
}

func TestForgetDropsTheMemoryAndItsCount(t *testing.T) {
	held := &fullMemory{}
	built := newRig(t, held)
	built.ledger.counts = memory.Counts{Counted: true, Memories: map[string]memory.Tally{"facts/a": {Recalls: 2}}}
	built.must(t, "forget", "--key", "facts/a")
	if tally, _ := built.ledger.counts.Of("facts/a"); held.deleted != "facts/a" || tally.Recalls != 0 {
		t.Fatalf("deleted = %q, recalls = %d, want facts/a gone with its count", held.deleted, tally.Recalls)
	}
	built.ledger.down = true
	if _, err := built.run(t.Context(), "forget", "--key", "facts/a"); !errors.Is(err, memory.ErrRecallsNotCleared) {
		t.Fatalf("forget with the ledger down = %v, want ErrRecallsNotCleared", err)
	}
}

func TestABackendThatCannotIsNamed(t *testing.T) {
	built := newRig(t, &plainMemory{})
	for verb, want := range map[string]error{"locate": memorycmd.ErrLocateUnsupported, "forget": memory.ErrForgetUnsupported} {
		if _, err := built.run(t.Context(), verb, "--key", "facts/a"); !errors.Is(err, want) {
			t.Fatalf("%s = %v, want %v", verb, err, want)
		}
	}
}

func TestAClosedMemoryIsNotEvenOpened(t *testing.T) {
	closed := func(context.Context) error { return errClosedMemory }
	reads := [][]string{{"search", "--text", "x"}, {"list"}, {"locate", "--key", "a"}}
	writes := [][]string{{"record", "--key", "a", "--kind", "decision"}, {"forget", "--key", "a"}, {"unlink", "--from", "a", "--to", "b"}}
	unread := newRig(t, &fullMemory{}, func(needs *memorycmd.Needs) { needs.MayRead = closed })
	unwritten := newRig(t, &fullMemory{}, func(needs *memorycmd.Needs) { needs.MayWrite = closed })
	for _, argv := range reads {
		requireClosed(t, unread, argv)
		unwritten.must(t, argv...)
	}
	for _, argv := range writes {
		requireClosed(t, unwritten, argv)
		unread.must(t, argv...)
	}
	if unread.lent != len(writes) || unwritten.lent != len(reads) {
		t.Fatalf("memory opened %d and %d times, want only for what is allowed", unread.lent, unwritten.lent)
	}
}

func requireClosed(t *testing.T, built *rig, argv []string) {
	t.Helper()
	if _, err := built.run(t.Context(), argv...); !errors.Is(err, errClosedMemory) {
		t.Fatalf("%v = %v, want the refusal", argv, err)
	}
}
