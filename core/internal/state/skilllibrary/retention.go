package skilllibrary

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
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
	var decided []int
	for _, proposalID := range ids {
		prop, loadErr := loadProposal(root, name, proposalID)
		if loadErr == nil && prop.Status != StatusOpen {
			decided = append(decided, proposalID)
		}
	}
	for _, proposalID := range decided[:max(0, len(decided)-MaxDecidedProposals)] {
		if err := root.RemoveAll(proposalPath(name, proposalID)); err != nil {
			slog.Warn("skill proposals: retirement failed", "skill", name, "proposal", proposalID, "err", err)
		}
	}
}
