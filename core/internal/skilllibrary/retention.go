package skilllibrary

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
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

const retiredPrefix = ".retired-"

func nextDecision(root *os.Root, name string) (int, error) {
	ids, err := proposalIDs(root, name)
	if err != nil {
		return 0, err
	}
	decided := decidedProposals(root, name, ids)
	if len(decided) == 0 {
		return 1, nil
	}
	return decided[len(decided)-1].Decision + 1, nil
}

func retireDecided(root *os.Root, name string) {
	ids, err := proposalIDs(root, name)
	if err != nil {
		slog.Warn("skill proposals: retirement skipped", "skill", name, "err", err)
		return
	}
	for _, proposalID := range retiredIDs(decidedProposals(root, name, ids), slices.Max(ids)) {
		hidden := path.Join(proposalsOf(name), retiredPrefix+strconv.Itoa(proposalID))
		if err := root.Rename(proposalPath(name, proposalID), hidden); err != nil {
			slog.Warn("skill proposals: retirement failed", "skill", name, "proposal", proposalID, "err", err)
		}
	}
	sweepRetired(root, name)
}

func sweepRetired(root *os.Root, name string) {
	entries, err := fs.ReadDir(root.FS(), proposalsOf(name))
	if err != nil {
		slog.Warn("skill proposals: retired proposals not removed", "skill", name, "err", err)
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), retiredPrefix) {
			continue
		}
		if err := root.RemoveAll(path.Join(proposalsOf(name), entry.Name())); err != nil {
			slog.Warn("skill proposals: retired proposal not removed", "skill", name, "entry", entry.Name(), "err", err)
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
		return cmp.Compare(first.Decision, second.Decision)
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
