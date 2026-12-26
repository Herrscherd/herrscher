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

type attempts map[int]time.Time

func (a attempts) tooSoon(followID int, now time.Time) bool {
	last, tried := a[followID]
	if !tried {
		return false
	}
	since := now.Sub(last)
	return since >= 0 && since < reviewPeriod
}

func (a attempts) keepOnly(follows []skilllibrary.Follow) {
	present := make(map[int]bool, len(follows))
	for index := range follows {
		present[follows[index].ID] = true
	}
	for followID := range a {
		if !present[followID] {
			delete(a, followID)
		}
	}
}

func (s *Service) due(follow skilllibrary.Follow) bool {
	if follow.Checked.IsZero() {
		return true
	}
	now := s.now()
	return follow.Checked.After(now) || now.Sub(follow.Checked) >= reviewPeriod
}

// ReviewDue checks once each followed repository whose last check is at least a day old, under permit, and returns the outcomes of the checks it made.
func (s *Service) ReviewDue(ctx context.Context, permit skilllibrary.Permit) ([]Outcome, error) {
	return s.review(ctx, permit, attempts{})
}

func (s *Service) review(ctx context.Context, permit skilllibrary.Permit, tried attempts) ([]Outcome, error) {
	follows, err := s.lib.Follows()
	if err != nil {
		return nil, err
	}
	tried.keepOnly(follows)
	now := s.now()
	var due []int
	for index := range follows {
		if s.due(follows[index]) && !tried.tooSoon(follows[index].ID, now) {
			due = append(due, follows[index].ID)
		}
	}
	return s.reviewEach(ctx, due, permit, tried)
}

func (s *Service) reviewEach(ctx context.Context, followIDs []int, permit skilllibrary.Permit, tried attempts) ([]Outcome, error) {
	var outcomes []Outcome
	for _, followID := range followIDs {
		outcome, reviewed, err := s.reviewOne(ctx, followID, permit)
		switch {
		case errors.Is(err, ErrBusy):
			return outcomes, nil
		case errors.Is(err, skilllibrary.ErrUnknownFollow):
			continue
		case err != nil:
			return outcomes, err
		case reviewed:
			outcomes = append(outcomes, outcome)
			if ctx.Err() == nil {
				tried[followID] = s.now()
			}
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

// Keep reviews the due followed repositories until ctx ends: a first pass shortly after the start, then one every ten minutes, with the permit rights returns.
func (s *Service) Keep(ctx context.Context, log *slog.Logger, rights func() (skilllibrary.Permit, error)) {
	loop := &reviewer{service: s, log: log, rights: rights, tried: attempts{}}
	first := time.NewTimer(reviewFirstPass)
	defer first.Stop()
	ticker := time.NewTicker(reviewEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-ticker.C:
		}
		loop.pass(ctx)
	}
}

type reviewer struct {
	service    *Service
	log        *slog.Logger
	rights     func() (skilllibrary.Permit, error)
	tried      attempts
	unreadable bool
}

func (r *reviewer) pass(ctx context.Context) {
	outcomes, err := r.review(ctx)
	logOutcomes(ctx, r.log, outcomes)
	if ctx.Err() != nil {
		return
	}
	if err == nil {
		r.unreadable = false
		return
	}
	if !r.unreadable {
		r.log.Warn("skill repo review: the followed repositories could not be read, they wait until they can", "fault", string(FaultOf(err)))
	}
	r.unreadable = true
}

func (r *reviewer) review(ctx context.Context) ([]Outcome, error) {
	permit, err := r.rights()
	if err != nil {
		return nil, err
	}
	return r.service.review(ctx, permit, r.tried)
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
