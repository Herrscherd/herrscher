package skillrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

const (
	lockName       = ".lock"
	checkoutPrefix = "checkout-"
	checkoutDir    = "repo"
	workDirMode    = 0o700
)

// ErrBusy reports that another review of the followed repositories held the lock for longer than the wait allowed, so nothing was changed.
var ErrBusy = errors.New("a review of the followed repositories is in progress: nothing was changed, try again shortly")

// Limits bound one follow: how long a clone may take, how many files and bytes its working tree may hold, and how long a call waits for the lock another review holds.
type Limits struct {
	CloneTimeout time.Duration
	MaxFiles     int
	MaxBytes     int64
	LockWait     time.Duration
}

const (
	defaultCloneTimeout = 2 * time.Minute
	defaultMaxFiles     = 4096
	defaultMaxBytes     = 64 << 20
	defaultLockWait     = 30 * time.Second
)

// DefaultLimits returns the limits a followed repository is held to in production.
func DefaultLimits() Limits {
	return Limits{CloneTimeout: defaultCloneTimeout, MaxFiles: defaultMaxFiles, MaxBytes: defaultMaxBytes, LockWait: defaultLockWait}
}

// Service follows repositories of skills into a library: it clones them in the work directory dir, serialises every change of the followed repositories under one lock, and records what each check saw.
type Service struct {
	lib    *skilllibrary.Library
	dir    string
	limits Limits
	now    func() time.Time
}

// Outcome is what one check of a followed repository did: its record after the check, what the check reported, and the reason it failed, if it did.
type Outcome struct {
	Follow skilllibrary.Follow
	Report Report
	Err    error
}

// NewService returns the service that follows repositories into lib, working in dir, under limits. A nil now reads the system clock.
func NewService(lib *skilllibrary.Library, dir string, limits Limits, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{lib: lib, dir: dir, limits: limits, now: now}
}

// Preview says what following follow would do, without fetching into the library or recording the follow.
func (s *Service) Preview(ctx context.Context, follow skilllibrary.Follow, opts Options) (Report, error) {
	var report Report
	err := s.locked(ctx, func() error {
		if err := s.checkNotFollowed(follow); err != nil {
			return err
		}
		opts.DryRun = true
		return s.withCheckout(ctx, follow, func(checkout, commit string) error {
			_, synced, err := Sync(ctx, s.lib, follow, checkout, commit, opts)
			report = synced
			return err
		})
	})
	return report, err
}

// Follow records follow, then checks it, and returns its record after the check. The error is the reason the follow was not recorded; a check that failed is in Outcome.Err, and the record keeps the reason.
func (s *Service) Follow(ctx context.Context, follow skilllibrary.Follow, opts Options) (Outcome, error) {
	var outcome Outcome
	err := s.locked(ctx, func() error {
		added, err := s.lib.AddFollow(ctx, follow)
		if err != nil {
			return err
		}
		outcome = s.refresh(ctx, added, opts)
		return nil
	})
	return outcome, err
}

// Check reads the followed repository id again and returns its record after the check. The error is the reason it could not be checked at all, such as an unknown id.
func (s *Service) Check(ctx context.Context, followID int, opts Options) (Outcome, error) {
	var outcome Outcome
	err := s.locked(ctx, func() error {
		current, err := s.lib.Follow(followID)
		if err != nil {
			return err
		}
		outcome = s.refresh(ctx, current, opts)
		return nil
	})
	return outcome, err
}

// CheckAll checks every followed repository in turn under one lock, and returns one outcome per repository, in id order.
func (s *Service) CheckAll(ctx context.Context, opts Options) ([]Outcome, error) {
	var outcomes []Outcome
	err := s.locked(ctx, func() error {
		follows, err := s.lib.Follows()
		if err != nil {
			return err
		}
		for index := range follows {
			outcomes = append(outcomes, s.refresh(ctx, follows[index], opts))
		}
		return nil
	})
	return outcomes, err
}

// Follows returns the repositories followed into the library.
func (s *Service) Follows() ([]skilllibrary.Follow, error) {
	return s.lib.Follows()
}

// Unfollow forgets the followed repository id under the same lock as the checks, so it never races with one. Its skills, versions and proposals stay in the library.
func (s *Service) Unfollow(ctx context.Context, followID int) error {
	return s.locked(ctx, func() error {
		return s.lib.RemoveFollow(ctx, followID)
	})
}

func (s *Service) refresh(ctx context.Context, follow skilllibrary.Follow, opts Options) Outcome {
	var next skilllibrary.Follow
	var report Report
	err := s.withCheckout(ctx, follow, func(checkout, commit string) error {
		updated, synced, syncErr := Sync(ctx, s.lib, follow, checkout, commit, opts)
		if syncErr != nil {
			return syncErr
		}
		next, report = updated, synced
		return nil
	})
	if err != nil {
		return s.fail(ctx, follow, err)
	}
	next.Checked, next.Error = s.now(), ""
	if err := s.lib.SaveFollow(ctx, next); err != nil {
		return s.fail(ctx, follow, err)
	}
	return Outcome{Follow: next, Report: report}
}

func (s *Service) fail(ctx context.Context, follow skilllibrary.Follow, cause error) Outcome {
	current, err := s.lib.Follow(follow.ID)
	if err != nil {
		return Outcome{Follow: follow, Err: cause}
	}
	current.Error, current.Checked = string(FaultOf(cause)), s.now()
	if err := s.lib.SaveFollow(ctx, current); err != nil {
		return Outcome{Follow: current, Err: errors.Join(cause, err)}
	}
	return Outcome{Follow: current, Err: cause}
}

func (s *Service) checkNotFollowed(candidate skilllibrary.Follow) error {
	follows, err := s.lib.Follows()
	if err != nil {
		return err
	}
	for index := range follows {
		if follows[index].Origin == candidate.Origin && follows[index].Ref == candidate.Ref && follows[index].Path == candidate.Path {
			return skilllibrary.ErrDuplicateFollow
		}
	}
	return nil
}

func (s *Service) locked(ctx context.Context, run func() error) error {
	if err := os.MkdirAll(s.dir, workDirMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	useErr := s.lockedIn(ctx, root, run)
	if closeErr := root.Close(); useErr == nil && closeErr != nil {
		return closeErr
	}
	return useErr
}

func (s *Service) lockedIn(ctx context.Context, root *os.Root, run func() error) error {
	waitCtx, cancel := context.WithTimeout(ctx, s.limits.LockWait)
	defer cancel()
	release, err := filelock.AcquireIn(waitCtx, root, lockName)
	if err != nil {
		if ctx.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return ErrBusy
		}
		return err
	}
	defer release()
	if err := s.removeLeftovers(); err != nil {
		return err
	}
	return run()
}

func (s *Service) removeLeftovers() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for index := range entries {
		if strings.HasPrefix(entries[index].Name(), checkoutPrefix) {
			if err := os.RemoveAll(filepath.Join(s.dir, entries[index].Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) withCheckout(ctx context.Context, follow skilllibrary.Follow, use func(checkout, commit string) error) (err error) {
	work, err := os.MkdirTemp(s.dir, checkoutPrefix)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, os.RemoveAll(work))
	}()
	checkout := filepath.Join(work, checkoutDir)
	commit, err := Fetch(ctx, s.limits, follow.Origin, follow.Ref, checkout)
	if err != nil {
		return err
	}
	located, err := Locate(checkout, follow.Path)
	if err != nil {
		return err
	}
	return use(located, commit)
}
