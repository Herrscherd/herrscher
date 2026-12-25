package state

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// Notifications returns the notification settings as they stand now.
func (s *State) Notifications() approval.Notifications {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notificationsLocked()
}

// ChangeNotifications computes the next settings from the current ones under the state lock and saves them only when they differ; a failed change or save leaves them as they were.
func (s *State) ChangeNotifications(change func(approval.Notifications) (approval.Notifications, error)) (approval.Notifications, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.notificationsLocked()
	next, err := change(current)
	if err != nil {
		return approval.Notifications{}, err
	}
	if next == current {
		return next, nil
	}
	previousFrom, previousTo, previousRemind := s.QuietFrom, s.QuietTo, s.ApprovalRemind
	s.QuietFrom, s.QuietTo = "", ""
	if next.Quiet.Set {
		s.QuietFrom, s.QuietTo = next.Quiet.From.String(), next.Quiet.To.String()
	}
	s.ApprovalRemind = next.Remind.String()
	err = s.saveOrRevertLocked(func() {
		s.QuietFrom, s.QuietTo, s.ApprovalRemind = previousFrom, previousTo, previousRemind
	})
	if err != nil {
		return approval.Notifications{}, err
	}
	return next, nil
}

func (s *State) notificationsLocked() approval.Notifications {
	return approval.Notifications{Quiet: s.quietHoursLocked(), Remind: s.approvalRemindLocked()}
}

func (s *State) quietHoursLocked() approval.QuietHours {
	quiet, err := approval.ParseQuietHours(s.QuietFrom, s.QuietTo)
	if err != nil {
		return approval.QuietHours{}
	}
	return quiet
}

func (s *State) approvalRemindLocked() time.Duration {
	remind, err := approval.ParseReminder(s.ApprovalRemind)
	if err != nil {
		return approval.DefaultReminder
	}
	return remind
}
