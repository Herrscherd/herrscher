package skilllibrary

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func refuseText(t *testing.T, lib *Library, by Author, text string) Proposal {
	t.Helper()
	prop := proposeText(t, lib, by, OriginAgent, text)
	refused, err := lib.Refuse(t.Context(), "demo", prop.ID, by, "no "+text, nil)
	if err != nil {
		t.Fatal(err)
	}
	return refused
}

func TestTheOldestDecidedProposalsAreRetiredAndNumbersAreNeverReused(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	open := proposeText(t, lib, by, OriginAgent, "still-open")
	for i := range MaxDecidedProposals + 1 {
		refuseText(t, lib, by, fmt.Sprintf("decided%d", i))
	}
	if _, err := lib.Proposal("demo", open.ID); err != nil {
		t.Fatalf("the open proposal was retired: %v", err)
	}
	if _, err := lib.Proposal("demo", open.ID+1); !errors.Is(err, ErrUnknownProposal) {
		t.Fatalf("the oldest decided proposal = %v, want ErrUnknownProposal", err)
	}
	if _, err := lib.Proposal("demo", open.ID+2); err != nil {
		t.Fatalf("the second oldest decided proposal was retired too: %v", err)
	}
	next := proposeText(t, lib, by, OriginAgent, "after-retirement")
	if next.ID != open.ID+MaxDecidedProposals+2 {
		t.Fatalf("new proposal id = %d, want %d: a retired number must not be reused", next.ID, open.ID+MaxDecidedProposals+2)
	}
}

func TestALateDecisionOnAnOldProposalOutlivesEarlierDecisions(t *testing.T) {
	clock := time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)
	lib := Open(t.TempDir(), func() time.Time {
		clock = clock.Add(time.Minute)
		return clock
	})
	by := mustAuthor(t)
	if _, _, err := lib.Create(t.Context(), personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	old := proposeText(t, lib, by, OriginAgent, "old")
	for i := range MaxDecidedProposals {
		refuseText(t, lib, by, fmt.Sprintf("newer%d", i))
	}
	if _, err := lib.Refuse(t.Context(), "demo", old.ID, by, "read this", nil); err != nil {
		t.Fatal(err)
	}
	kept, err := lib.Proposal("demo", old.ID)
	if err != nil {
		t.Fatalf("the proposal decided last was retired at once: %v", err)
	}
	if kept.Reason != "read this" {
		t.Fatalf("reason = %q, want the one just given", kept.Reason)
	}
	if _, err := lib.Proposal("demo", old.ID+1); !errors.Is(err, ErrUnknownProposal) {
		t.Fatalf("the proposal decided first = %v, want ErrUnknownProposal", err)
	}
}

func TestTheHighestNumberIsNeverRetired(t *testing.T) {
	decided := make([]Proposal, MaxDecidedProposals+2)
	for index := range decided {
		decided[index].ID = len(decided) - index
	}
	if got, want := retiredIDs(decided, len(decided)), []int{len(decided) - 1}; !slices.Equal(got, want) {
		t.Fatalf("retired = %v, want %v: retiring the highest number would free it for the next proposal", got, want)
	}
}

func TestTheProposalJustDecidedIsKeptWhateverTheClockSays(t *testing.T) {
	for name, step := range map[string]time.Duration{"backwards": -time.Hour, "stopped": 0} {
		t.Run(name, func(t *testing.T) {
			acceptTheOldestAfterNewerRefusals(t, step)
		})
	}
}

func acceptTheOldestAfterNewerRefusals(t *testing.T, step time.Duration) {
	t.Helper()
	clock := time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)
	lib := Open(t.TempDir(), func() time.Time {
		clock = clock.Add(step)
		return clock
	})
	by := mustAuthor(t)
	if _, _, err := lib.Create(t.Context(), personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	old := proposeText(t, lib, by, OriginAgent, "old")
	for i := range MaxDecidedProposals {
		refuseText(t, lib, by, fmt.Sprintf("newer%d", i))
	}
	skill, _, err := lib.Accept(t.Context(), "demo", old.ID, 0, by, nil)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := lib.Proposal("demo", old.ID)
	if err != nil {
		t.Fatalf("the proposal version %d cites was retired at once: %v", skill.Current().Number, err)
	}
	if kept.Version != skill.Current().Number {
		t.Fatalf("version = %d, want %d", kept.Version, skill.Current().Number)
	}
	if _, err := lib.Proposal("demo", old.ID+1); !errors.Is(err, ErrUnknownProposal) {
		t.Fatalf("the proposal decided first = %v, want ErrUnknownProposal", err)
	}
}

func TestAListingDuringRetirementsReportsNothingUnreadable(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	stop := make(chan struct{})
	faults := make(chan error, 1)
	go func() {
		defer close(faults)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := lib.Proposals("demo"); err != nil {
				faults <- err
				return
			}
		}
	}()
	for i := range 3 * MaxDecidedProposals {
		refuseText(t, lib, by, fmt.Sprintf("text%d", i))
	}
	close(stop)
	if err := <-faults; err != nil {
		t.Fatalf("a listing during retirements reported %v", err)
	}
}

func TestAProposalDirectoryWithoutItsRecordStaysReported(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "text")
	if err := os.Remove(filepath.Join(dir, "demo", "proposals", "1", proposalRecordFile)); err != nil {
		t.Fatal(err)
	}
	_, err := lib.Proposals("demo")
	var unreadable *UnreadableProposalError
	if !errors.As(err, &unreadable) || unreadable.ID != prop.ID {
		t.Fatalf("listing = %v, want proposal %d reported unreadable", err, prop.ID)
	}
}

func TestAFailedRemovalDoesNotFailTheDecisionAndIsFinishedByTheNext(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	for i := range MaxDecidedProposals {
		refuseText(t, lib, by, fmt.Sprintf("old%d", i))
	}
	proposals := filepath.Join(dir, "demo", "proposals")
	if err := os.Chmod(filepath.Join(proposals, "1"), 0o500); err != nil {
		t.Fatal(err)
	}
	if late := refuseText(t, lib, by, "late"); late.Status != StatusRefused {
		t.Fatalf("refuse left the proposal %q, want refused", late.Status)
	}
	if _, err := lib.Proposals("demo"); err != nil {
		t.Fatalf("listing after a failed removal: %v", err)
	}
	hidden := filepath.Join(proposals, retiredPrefix+"1")
	if err := os.Chmod(hidden, 0o700); err != nil {
		t.Fatalf("the retired proposal was not set aside: %v", err)
	}
	refuseText(t, lib, by, "next")
	if _, err := os.Lstat(hidden); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the retired proposal = %v, want it removed by the next decision", err)
	}
}

func TestAProposalThatCannotBeSetAsideStaysReadableUntilTheNextDecision(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	for i := range MaxDecidedProposals {
		refuseText(t, lib, by, fmt.Sprintf("old%d", i))
	}
	late := proposeText(t, lib, by, OriginAgent, "late")
	proposals := filepath.Join(dir, "demo", "proposals")
	if err := os.Chmod(proposals, 0o500); err != nil {
		t.Fatal(err)
	}
	_, refusal := lib.Refuse(t.Context(), "demo", late.ID, by, "no", nil)
	if err := os.Chmod(proposals, 0o700); err != nil {
		t.Fatal(err)
	}
	if refusal != nil {
		t.Fatalf("refuse while nothing can be set aside = %v, want the decision kept", refusal)
	}
	if _, err := lib.Proposal("demo", 1); err != nil {
		t.Fatalf("the proposal that could not be set aside = %v, want it readable", err)
	}
	refuseText(t, lib, by, "next")
	if _, err := lib.Proposal("demo", 1); !errors.Is(err, ErrUnknownProposal) {
		t.Fatalf("the oldest proposal after the next decision = %v, want ErrUnknownProposal", err)
	}
}

func TestANoteOrReasonOverTheLimitIsRefusedByEveryWrite(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	long := strings.Repeat("n", MaxNoteBytes+1)
	ctx := t.Context()
	if _, _, err := lib.Create(ctx, personSpec(t, "other"), by, body("x"), long, nil); !errors.Is(err, ErrNoteTooLong) {
		t.Fatalf("create with a long note = %v, want ErrNoteTooLong", err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("two"), long, nil); !errors.Is(err, ErrNoteTooLong) {
		t.Fatalf("version with a long note = %v, want ErrNoteTooLong", err)
	}
	if _, _, err := lib.Revert(ctx, "demo", 1, 1, by, long, nil); !errors.Is(err, ErrNoteTooLong) {
		t.Fatalf("revert with a long note = %v, want ErrNoteTooLong", err)
	}
	if _, _, err := lib.Propose(ctx, "demo", by, OriginAgent, Sender{}, body("three"), long, nil); !errors.Is(err, ErrNoteTooLong) {
		t.Fatalf("proposal with a long note = %v, want ErrNoteTooLong", err)
	}
	prop := proposeText(t, lib, by, OriginAgent, "four")
	if _, err := lib.Refuse(ctx, "demo", prop.ID, by, long, nil); !errors.Is(err, ErrNoteTooLong) {
		t.Fatalf("refusal with a long reason = %v, want ErrNoteTooLong", err)
	}
	exact := strings.Repeat("n", MaxNoteBytes)
	if _, _, err := lib.Propose(ctx, "demo", by, OriginAgent, Sender{}, body("five"), exact, nil); err != nil {
		t.Fatalf("proposal with a note of exactly the limit: %v", err)
	}
}

func TestTheOpenProposalsOfOneSkillAreCapped(t *testing.T) {
	lib, _, _ := seededProposalLibrary(t)
	for writer := range MaxOpenProposals / MaxOpenPerAuthor {
		author, err := NewAuthor(fmt.Sprintf("writer%d", writer))
		if err != nil {
			t.Fatal(err)
		}
		for i := range MaxOpenPerAuthor {
			proposeText(t, lib, author, OriginAgent, fmt.Sprintf("w%d-%d", writer, i))
		}
	}
	fifth, err := NewAuthor("fifth")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = lib.Propose(t.Context(), "demo", fifth, OriginPerson, Sender{}, body("extra"), "", nil)
	if !errors.Is(err, ErrTooManyProposals) || !strings.Contains(err.Error(), fmt.Sprintf("%d open proposals on this skill", MaxOpenProposals)) {
		t.Fatalf("proposal beyond the skill cap = %v, want ErrTooManyProposals on the skill", err)
	}
}
