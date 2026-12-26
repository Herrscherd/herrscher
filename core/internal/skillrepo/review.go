package skillrepo

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

const (
	reviewPeriod    = 24 * time.Hour
	reviewFirstPass = time.Minute
	reviewEvery     = 10 * time.Minute
)

// due reports whether follow is to be reviewed now: it was never checked, its last check is a period old or more, or its last check is dated after now, as a clock set back leaves it.
func (s *Service) due(follow skilllibrary.Follow) bool {
	if follow.Checked.IsZero() {
		return true
	}
	now := s.now()
	return follow.Checked.After(now) || now.Sub(follow.Checked) >= reviewPeriod
}

// ReviewDue checks each followed repository that is due, one at a time under its own lock, with the rights of permit and without creating any skill, and returns the outcomes of the checks it ran.
func (s *Service) ReviewDue(ctx context.Context, permit skilllibrary.Permit) ([]Outcome, error) {
	follows, err := s.lib.Follows()
	if err != nil {
		return nil, err
	}
	var outcomes []Outcome
	for index := range follows {
		if !s.due(follows[index]) {
			continue
		}
		outcome, reviewed, err := s.reviewOne(ctx, follows[index].ID, permit)
		switch {
		case errors.Is(err, ErrBusy):
			return outcomes, nil
		case err != nil:
			return outcomes, err
		case reviewed:
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes, nil
}

func (s *Service) reviewOne(parent context.Context, followID int, permit skilllibrary.Permit) (Outcome, bool, error) {
	ctx, cancel := context.WithTimeout(parent, s.limits.OneBound())
	defer cancel()
	var outcome Outcome
	reviewed := false
	err := s.locked(ctx, func() error {
		current, err := s.lib.Follow(followID)
		if err != nil {
			return err
		}
		if !s.due(current) {
			return nil
		}
		outcome = s.refresh(ctx, current, Options{Author: current.By, Permit: permit})
		reviewed = true
		return nil
	})
	return outcome, reviewed, err
}

// Keep runs ReviewDue until ctx ends: a first pass shortly after the start, then one every reviewEvery. rights gives the permit each pass acts with.
func (s *Service) Keep(ctx context.Context, log *slog.Logger, rights func() (skilllibrary.Permit, error)) {
	first := time.NewTimer(reviewFirstPass)
	defer first.Stop()
	ticker := time.NewTicker(reviewEvery)
	defer ticker.Stop()
	unreadable := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-ticker.C:
		}
		unreadable = s.keepPass(ctx, log, rights, unreadable)
	}
}

func (s *Service) keepPass(ctx context.Context, log *slog.Logger, rights func() (skilllibrary.Permit, error), unreadable bool) bool {
	permit, err := rights()
	if err == nil {
		var outcomes []Outcome
		outcomes, err = s.ReviewDue(ctx, permit)
		logOutcomes(ctx, log, outcomes)
	}
	if ctx.Err() != nil {
		return unreadable
	}
	if err == nil {
		return false
	}
	if !unreadable {
		log.Warn("skill repo review: the followed repositories could not be read, they wait until they can", "err", err)
	}
	return true
}

func logOutcomes(ctx context.Context, log *slog.Logger, outcomes []Outcome) {
	for index := range outcomes {
		outcome := outcomes[index]
		switch {
		case outcome.Err == nil:
			log.Info("skill repo review: a followed repository was checked", "follow", outcome.Follow.ID, "proposed", len(outcome.Report.Proposed))
		case ctx.Err() == nil:
			log.Warn("skill repo review: a followed repository could not be checked", "follow", outcome.Follow.ID, "fault", string(FaultOf(outcome.Err)))
		}
	}
}
