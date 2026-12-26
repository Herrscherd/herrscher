// Package skillopening records which skills of the library a session opened in each turn, in daily files next to the usage ledger, and reads them back for the skill commands.
package skillopening

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/jsonl"
)

// Retention is how long an opening is kept, the same as the usage ledger.
const Retention = dayfiles.Retention

// Opening is one skill of the library a session opened in one turn: the version it had, the agent and project of the session, and the turn that opened it.
type Opening struct {
	Time    time.Time `json:"time"`
	Skill   string    `json:"skill"`
	Version int       `json:"version"`
	Agent   string    `json:"agent,omitempty"`
	Session string    `json:"session"`
	Project string    `json:"project,omitempty"`
	Turn    string    `json:"turn,omitempty"`
}

// Store is the directory of the daily opening files.
type Store struct {
	Dir string
	Now func() time.Time
}

type dedupeKey struct {
	session string
	turn    string
	skill   string
}

func keyOf(opening Opening) dedupeKey {
	return dedupeKey{session: opening.Session, turn: opening.Turn, skill: opening.Skill}
}

// Record appends the openings to the files of their days. An opening of a turn already written for the same session and skill is not written again, so a turn taken up again the same day or the next one counts once.
func (s Store) Record(ctx context.Context, openings []Opening) error {
	byDay := make(map[string][]Opening)
	for index := range openings {
		name := dayfiles.FileName(openings[index].Time)
		byDay[name] = append(byDay[name], openings[index])
	}
	errs := make([]error, 0, len(byDay)+1)
	for _, name := range slices.Sorted(maps.Keys(byDay)) {
		errs = append(errs, s.recordDay(ctx, name, byDay[name]))
	}
	errs = append(errs, dayfiles.Prune(s.Dir, dayfiles.TruncDay(s.now().Add(-Retention))))
	return errors.Join(errs...)
}

func (s Store) recordDay(ctx context.Context, name string, openings []Opening) error {
	return dayfiles.WithDay(ctx, s.Dir, name, func(root *os.Root) error {
		written, err := readDayIn(root, name)
		if err != nil {
			return err
		}
		dayBefore, beforeErr := readDayIn(root, dayfiles.FileName(openings[0].Time.AddDate(0, 0, -1)))
		seen := make(map[dedupeKey]bool, len(written)+len(dayBefore))
		for _, opening := range slices.Concat(dayBefore, written) {
			seen[keyOf(opening)] = true
		}
		var data []byte
		for _, opening := range openings {
			key := keyOf(opening)
			if opening.Turn != "" && seen[key] {
				continue
			}
			seen[key] = true
			line, encodeErr := dayfiles.Encode(opening)
			if encodeErr != nil {
				return fmt.Errorf("skill opening: %w", encodeErr)
			}
			data = append(append(data, line...), '\n')
		}
		if len(data) == 0 {
			return beforeErr
		}
		_, err = jsonl.AppendLineIn(root, name, data, dayfiles.FileMode)
		return errors.Join(beforeErr, err)
	})
}

// Openings returns the openings written at since or later, up to now, with the names of the day files that could not be read; those days are left out and the others are still returned.
func (s Store) Openings(since, now time.Time) ([]Opening, []string, error) {
	root, err := os.OpenRoot(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("skill openings: %w", err)
	}
	var out []Opening
	var unreadable []string
	for at := dayfiles.TruncDay(since); !at.After(now); at = at.AddDate(0, 0, 1) {
		name := dayfiles.FileName(at)
		written, readErr := readDayIn(root, name)
		if readErr != nil {
			unreadable = append(unreadable, name)
			continue
		}
		for _, opening := range written {
			if !opening.Time.Before(since) {
				out = append(out, opening)
			}
		}
	}
	return out, unreadable, root.Close()
}

func (s Store) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func readDayIn(root *os.Root, name string) ([]Opening, error) {
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skill openings: %w", err)
	}
	defer func() { obs.LogCleanup(file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("skill openings %s: %w", name, err)
	}
	if info.Size() > dayfiles.MaxFile {
		return nil, dayfiles.ErrTruncated
	}
	written, _, err := dayfiles.Decode[Opening](file, name)
	return written, err
}
