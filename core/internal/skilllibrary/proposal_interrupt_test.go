package skilllibrary

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAnAcceptInterruptedAfterTheVersionLeavesTheProposalClosable(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := t.Context()
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), body("one"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Propose(ctx, "demo", mustAuthor(t), OriginAgent, Sender{}, body("two"), "", nil); err != nil {
		t.Fatal(err)
	}
	proposalDir := filepath.Join(dir, "demo", "proposals", "1")
	if err := os.Chmod(proposalDir, 0o500); err != nil {
		t.Fatal(err)
	}
	_, _, acceptErr := lib.Accept(ctx, "demo", 1, 0, mustAuthor(t), nil)
	if err := os.Chmod(proposalDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if acceptErr == nil {
		t.Fatal("accept with an unwritable proposal succeeded")
	}
	var partial *PartialAcceptanceError
	if !errors.As(acceptErr, &partial) || partial.Version != 2 || partial.ProposalID != 1 {
		t.Fatalf("interrupted accept = %v, want a PartialAcceptanceError for version 2 and proposal 1", acceptErr)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if skill.Current().Number != 2 {
		t.Fatalf("interrupted accept left version %d, want the written version 2", skill.Current().Number)
	}
	open, err := lib.Proposal("demo", 1)
	if err != nil {
		t.Fatal(err)
	}
	if open.Status != StatusOpen {
		t.Fatalf("interrupted accept left the proposal %q, want open", open.Status)
	}
	refused, err := lib.Refuse(ctx, "demo", 1, mustAuthor(t), "already in version 2", nil)
	if err != nil {
		t.Fatalf("refuse after the interrupted accept: %v", err)
	}
	if refused.Status != StatusRefused {
		t.Fatalf("refuse left the proposal %q, want refused", refused.Status)
	}
}
