package skilllibrary

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
)

// MaxNoteBytes bounds a note, a version note or a refusal reason; MaxDecidedProposals bounds the decided proposals kept per skill.
const (
	MaxNoteBytes        = 2 << 10
	MaxDecidedProposals = 20
)

// ErrNoteTooLong reports a note or a reason longer than MaxNoteBytes.
var ErrNoteTooLong = errors.New("a note or a reason is longer than the limit")

func checkNote(note string) error {
	if len(note) > MaxNoteBytes {
		return fmt.Errorf("%d bytes at most: %w", MaxNoteBytes, ErrNoteTooLong)
	}
	return nil
}

// PartialAcceptanceError reports an acceptance that wrote its version but not its decision: the version is active and the proposal stays open.
type PartialAcceptanceError struct {
	Skill      string
	ProposalID int
	Version    int
	Err        error
}

func (e *PartialAcceptanceError) Error() string {
	return fmt.Sprintf("%s: version %d is active, proposal %d stays open: %v", e.Skill, e.Version, e.ProposalID, e.Err)
}

func (e *PartialAcceptanceError) Unwrap() error {
	return e.Err
}

func retireDecided(root *os.Root, name string) {
	ids, err := proposalIDs(root, name)
	if err != nil {
		slog.Warn("skill proposals: retirement skipped", "skill", name, "err", err)
		return
	}
	for _, proposalID := range retiredIDs(decidedProposals(root, name, ids), slices.Max(ids)) {
		if err := root.RemoveAll(proposalPath(name, proposalID)); err != nil {
			slog.Warn("skill proposals: retirement failed", "skill", name, "proposal", proposalID, "err", err)
		}
	}
}

func decidedProposals(root *os.Root, name string, ids []int) []Proposal {
	var decided []Proposal
	for _, proposalID := range ids {
		prop, err := loadProposal(root, name, proposalID)
		if err == nil && prop.Status != StatusOpen {
			decided = append(decided, prop)
		}
	}
	slices.SortStableFunc(decided, func(first, second Proposal) int {
		return first.DecidedAt.Compare(second.DecidedAt)
	})
	return decided
}

func retiredIDs(decided []Proposal, lastID int) []int {
	var retired []int
	for index := range decided[:max(0, len(decided)-MaxDecidedProposals)] {
		if proposalID := decided[index].ID; proposalID != lastID {
			retired = append(retired, proposalID)
		}
	}
	return retired
}
