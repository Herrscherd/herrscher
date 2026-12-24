package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// Holdings says which skills an owner may still hold, as the library reads them under its lock.
type Holdings struct {
	owned      bool
	unreadable []string
}

// Owned reports whether a readable skill belongs to the owner.
func (h Holdings) Owned() bool {
	return h.owned
}

// Unreadable returns the names of the records that cannot be read, so that their owner is unknown.
func (h Holdings) Unreadable() []string {
	return slices.Clone(h.unreadable)
}

// MayHold reports whether the owner may hold a skill, either a readable one or an unreadable one.
func (h Holdings) MayHold() bool {
	return h.owned || len(h.unreadable) > 0
}

// HoldingsOf calls use with the holdings of owner, read under the library lock until use returns.
func (l *Library) HoldingsOf(ctx context.Context, owner Owner, use func(Holdings) error) error {
	return l.mutate(ctx, func(root *os.Root) error {
		holdings, err := scanHoldings(root, owner)
		if err != nil {
			return err
		}
		return use(holdings)
	})
}

func scanHoldings(root *os.Root, owner Owner) (Holdings, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return Holdings{}, err
	}
	var holdings Holdings
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !isSkillEntry(entry) {
			continue
		}
		rec, loadErr := loadRecord(root, entry.Name())
		var corrupt *CorruptError
		switch {
		case errors.Is(loadErr, ErrUnknownSkill):
		case errors.As(loadErr, &corrupt):
			holdings.unreadable = append(holdings.unreadable, corrupt.Skill)
		case loadErr != nil:
			return Holdings{}, loadErr
		case rec.Owner == owner:
			holdings.owned = true
		}
	}
	return holdings, nil
}
