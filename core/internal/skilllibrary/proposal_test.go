package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func seededProposalLibrary(t *testing.T) (*Library, string, Author) {
	t.Helper()
	lib, dir := openTemp(t)
	by := mustAuthor(t)
	if _, _, err := lib.Create(t.Context(), personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	return lib, dir, by
}

func proposeText(t *testing.T, lib *Library, by Author, origin Origin, text string) Proposal {
	t.Helper()
	prop, _, err := lib.Propose(t.Context(), "demo", by, origin, Sender{}, body(text), "note "+text, nil)
	if err != nil {
		t.Fatal(err)
	}
	return prop
}

func TestProposeChangesNothingUntilAccepted(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "p1")
	if prop.ID != 1 || prop.Base != 1 || prop.Status != StatusOpen || prop.Origin != OriginAgent {
		t.Fatalf("proposal = %+v", prop)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 1 || skill.Current().Number != 1 {
		t.Fatalf("a proposal changed the skill: %+v", skill.Versions())
	}
	if readContent(t, lib, 1)["scripts/run.sh"] != "echo v1" {
		t.Fatal("current content changed by a proposal")
	}
}

func TestAcceptMakesAVersionOfTheProposalAuthor(t *testing.T) {
	lib, _, _ := seededProposalLibrary(t)
	proposer := mustAuthor(t)
	prop := proposeText(t, lib, proposer, OriginPerson, "p1")
	accepter, err := NewAuthor("admin")
	if err != nil {
		t.Fatal(err)
	}
	skill, _, err := lib.Accept(t.Context(), "demo", prop.ID, 0, accepter, nil)
	if err != nil {
		t.Fatal(err)
	}
	if skill.Current().Number != 2 || skill.Current().Proposal != prop.ID || skill.Current().AcceptedBy == nil || *skill.Current().AcceptedBy != accepter {
		t.Fatalf("version = %+v", skill.Current())
	}
	if skill.Current().Author != proposer {
		t.Fatalf("author = %v; want the proposal author", skill.Current().Author)
	}
	if readContent(t, lib, 2)["scripts/run.sh"] != "echo p1" {
		t.Fatal("accepted version does not hold the proposed content")
	}
	decided, err := lib.Proposal("demo", prop.ID)
	if err != nil {
		t.Fatal(err)
	}
	if decided.Status != StatusAccepted || decided.Version != 2 || decided.Decider == nil || *decided.Decider != accepter {
		t.Fatalf("decided = %+v", decided)
	}
}

func TestRefusedProposalCannotBeAcceptedNorRefusedAgain(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "p1")
	refused, err := lib.Refuse(t.Context(), "demo", prop.ID, by, "not wanted", nil)
	if err != nil {
		t.Fatal(err)
	}
	if refused.Status != StatusRefused || refused.Reason != "not wanted" {
		t.Fatalf("refused = %+v", refused)
	}
	if _, _, err := lib.Accept(t.Context(), "demo", prop.ID, 0, by, nil); !errors.Is(err, ErrProposalClosed) {
		t.Fatalf("accept after refusal = %v; want ErrProposalClosed", err)
	}
	if _, err := lib.Refuse(t.Context(), "demo", prop.ID, by, "", nil); !errors.Is(err, ErrProposalClosed) {
		t.Fatalf("refuse twice = %v; want ErrProposalClosed", err)
	}
}

func TestBaseMovedRefusesAcceptUnlessExpectedVersionIsGiven(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "p1")
	if _, _, err := lib.AddVersion(t.Context(), "demo", 1, by, body("v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	_, _, err := lib.Accept(t.Context(), "demo", prop.ID, 0, by, nil)
	if !isMoved(err) {
		t.Fatalf("accept on moved base = %v; want VersionMovedError", err)
	}
	var moved *VersionMovedError
	if !errors.As(err, &moved) || moved.Expected != 1 || moved.Current != 2 {
		t.Fatalf("moved = %+v; want expected 1 current 2", moved)
	}
	if skill, err := lib.Get("demo"); err != nil || skill.Current().Number != 2 {
		t.Fatalf("refused accept changed the skill: %v %+v", err, skill)
	}
	if _, _, err := lib.Accept(t.Context(), "demo", prop.ID, 2, by, nil); err != nil {
		t.Fatalf("accept with expected version 2: %v", err)
	}
}

func TestDigestMismatchOnDiskRefusesAccept(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "p1")
	tampered := filepath.Join(dir, "demo", "proposals", strconv.Itoa(prop.ID), "content", "scripts", "run.sh")
	if err := os.WriteFile(tampered, []byte("echo evil"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := lib.Accept(t.Context(), "demo", prop.ID, 0, by, nil)
	if !isCorrupt(err) || !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("accept of tampered proposal = %v; want CorruptError wrapping ErrDigestMismatch", err)
	}
	if skill, getErr := lib.Get("demo"); getErr != nil || skill.Current().Number != 1 {
		t.Fatalf("tampered proposal reached the skill: %v", getErr)
	}
}

func TestMissingProposalContentIsCorrupt(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "p1")
	if err := os.RemoveAll(filepath.Join(dir, "demo", "proposals", strconv.Itoa(prop.ID), "content")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.OpenProposal("demo", prop.ID); !isCorrupt(err) || !errors.Is(err, ErrMissingContent) {
		t.Fatalf("open without content = %v; want CorruptError wrapping ErrMissingContent", err)
	}
	if _, _, err := lib.Accept(t.Context(), "demo", prop.ID, 0, by, nil); !isCorrupt(err) {
		t.Fatalf("accept without content = %v; want CorruptError", err)
	}
}

func TestOpenProposalLimitPerSkillAndPerAuthor(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	for i := range MaxOpenPerAuthor {
		proposeText(t, lib, by, OriginAgent, fmt.Sprintf("p%d", i))
	}
	if _, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{}, body("extra"), "", nil); !errors.Is(err, ErrTooManyProposals) {
		t.Fatalf("sixth proposal of one author = %v; want ErrTooManyProposals", err)
	}
	another, err := NewAuthor("other")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Propose(t.Context(), "demo", another, OriginPerson, Sender{}, body("theirs"), "", nil); err != nil {
		t.Fatalf("another author on the same skill: %v", err)
	}
}

func TestPluginSkillRefusesProposals(t *testing.T) {
	lib, _ := openTemp(t)
	by := mustAuthor(t)
	plugin := Spec{Name: "demo", Owner: mustOwner(t, OwnerPerson, "local"), Source: SourcePlugin}
	if _, _, err := lib.Create(t.Context(), plugin, by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{}, body("p1"), "", nil); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("propose on plugin skill = %v; want ErrReadOnly", err)
	}
}

func TestRefusedPermitWritesNoProposal(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	deny := func(Skill) error { return ErrUnknownSkill }
	if _, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{}, body("p1"), "", deny); !errors.Is(err, ErrUnknownSkill) {
		t.Fatalf("propose under refusing permit = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo", "proposals")); !os.IsNotExist(err) {
		t.Fatalf("refused propose left proposals behind: %v", err)
	}
	prop := proposeText(t, lib, by, OriginAgent, "p2")
	if _, _, err := lib.Accept(t.Context(), "demo", prop.ID, 0, by, deny); !errors.Is(err, ErrUnknownSkill) {
		t.Fatalf("accept under refusing permit = %v", err)
	}
	if got, err := lib.Proposal("demo", prop.ID); err != nil || got.Status != StatusOpen {
		t.Fatalf("refused accept changed the proposal: %v %+v", err, got)
	}
}

func TestSameContentAsCurrentIsNotProposed(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	if _, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{}, body("v1"), "", nil); !errors.Is(err, ErrSameContent) {
		t.Fatalf("propose current content = %v; want ErrSameContent", err)
	}
}

func TestInvalidOriginIsRefused(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	if _, _, err := lib.Propose(t.Context(), "demo", by, Origin("robot"), Sender{}, body("p1"), "", nil); !errors.Is(err, ErrInvalidOrigin) {
		t.Fatalf("invalid origin = %v; want ErrInvalidOrigin", err)
	}
}

func TestUnreadableProposalDoesNotBlockOthers(t *testing.T) {
	lib, dir, by := seededProposalLibrary(t)
	bad := proposeText(t, lib, by, OriginAgent, "p1")
	good := proposeText(t, lib, by, OriginPerson, "p2")
	if err := os.WriteFile(filepath.Join(dir, "demo", "proposals", strconv.Itoa(bad.ID), "proposal.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := lib.Proposals("demo")
	if !isCorrupt(err) {
		t.Fatalf("list with an unreadable proposal = %v; want CorruptError", err)
	}
	if len(found) != 1 || found[0].ID != good.ID {
		t.Fatalf("readable proposals = %+v; want only %d", found, good.ID)
	}
	if _, _, err := lib.Accept(t.Context(), "demo", good.ID, 0, by, nil); err != nil {
		t.Fatalf("accept of readable proposal next to a corrupt one: %v", err)
	}
	if _, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{}, body("p3"), "", nil); err != nil {
		t.Fatalf("propose next to a corrupt proposal: %v", err)
	}
}

func TestConcurrentAcceptsLetExactlyOneWin(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	prop := proposeText(t, lib, by, OriginAgent, "p1")
	const racers = 6
	errs := make(chan error, racers)
	var wg sync.WaitGroup
	for range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := lib.Accept(context.Background(), "demo", prop.ID, 0, by, nil)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	var wins int
	for err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrProposalClosed) || isMoved(err):
		default:
			t.Fatalf("unexpected racer error: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("wins = %d; want exactly 1", wins)
	}
	if skill, err := lib.Get("demo"); err != nil || skill.Current().Number != 2 {
		t.Fatalf("after the race: %v %+v", err, skill.Versions())
	}
}
