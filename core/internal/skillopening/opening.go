// Package skillopening records which skills of the library a session opened in each turn, in daily files next to the usage ledger, and reads them back for the skill commands.
package skillopening

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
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

func (s Store) log() dayfiles.Log[Opening, dedupeKey] {
	return dayfiles.Log[Opening, dedupeKey]{Dir: s.Dir, Now: s.Now, When: openingTime, Key: keyOf}
}

func openingTime(opening Opening) time.Time {
	return opening.Time
}

func keyOf(opening Opening) (dedupeKey, bool) {
	return dedupeKey{session: opening.Session, turn: opening.Turn, skill: opening.Skill}, opening.Turn != ""
}

// Record appends the openings to the files of their days. An opening of a turn already written for the same session and skill is not written again, so a turn taken up again the same day or the next one counts once.
func (s Store) Record(ctx context.Context, openings []Opening) error {
	return s.log().Record(ctx, openings)
}

// Openings returns the openings written at since or later, up to now, with the names of the day files that could not be read; those days are left out and the others are still returned.
func (s Store) Openings(since, now time.Time) ([]Opening, []string, error) {
	return s.log().Read(since, now)
}
