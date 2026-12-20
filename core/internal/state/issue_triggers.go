package state

import (
	"maps"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxTakenIssues = 200

// IssueWatch is how far one issue filter of a repository has been read. Since is the
// instant the next read starts from, inclusive; Revision is the forge's version of the
// listing that read produced, valid only while Since is unchanged.
type IssueWatch struct {
	Since    time.Time          `json:"since,omitzero"`
	Revision contracts.Revision `json:"revision,omitempty"`
}

// TakenIssue is an issue taken for session Session at At, with its task boxes, its seed state and its session identity.
type TakenIssue struct {
	Number      int       `json:"number"`
	Session     string    `json:"session"`
	At          time.Time `json:"at,omitzero"`
	Read        bool      `json:"read,omitempty"`
	Checked     int       `json:"checked,omitempty"`
	Total       int       `json:"total,omitempty"`
	Seeded      bool      `json:"seeded,omitempty"`
	Failures    int       `json:"failures,omitempty"`
	Incarnation string    `json:"incarnation,omitempty"`
}

func (s *State) takenIssueLocked(repo string, number int) (int, int, bool) {
	idx, ok := s.issueTriggerIndexLocked(repo)
	if !ok {
		return 0, 0, false
	}
	tidx := slices.IndexFunc(s.IssueTriggers[idx].Taken, func(taken TakenIssue) bool { return taken.Number == number })
	return idx, tidx, tidx >= 0
}

// MarkIssueSeeded records that the task of issue number of repo reached its session; the mark stays even when the save fails.
func (s *State) MarkIssueSeeded(repo string, number int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, tidx, ok := s.takenIssueLocked(repo, number)
	if !ok || s.IssueTriggers[idx].Taken[tidx].Seeded {
		return nil
	}
	s.IssueTriggers[idx].Taken[tidx].Seeded = true
	return s.saveLocked()
}

// SessionIncarnation returns the identity of the session named name, empty when there is none.
func (s *State) SessionIncarnation(name string) string {
	sess, ok := s.FindSession(name)
	if !ok {
		return ""
	}
	return sess.Incarnation
}

// BindIssueSession records the identity of the session that took issue number of repo, so a later tick knows it.
func (s *State) BindIssueSession(repo string, number int, incarnation string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, tidx, ok := s.takenIssueLocked(repo, number)
	if !ok {
		return nil
	}
	s.IssueTriggers[idx].Taken[tidx].Incarnation = incarnation
	return s.saveLocked()
}

// FailIssueSeed counts one refused task of issue number of repo and returns the count.
func (s *State) FailIssueSeed(repo string, number int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, tidx, ok := s.takenIssueLocked(repo, number)
	if !ok {
		return 0, nil
	}
	failures := s.IssueTriggers[idx].Taken[tidx].Failures + 1
	return failures, setAndSaveLocked(s, &s.IssueTriggers[idx].Taken[tidx].Failures, failures)
}

// RetakeIssue gives issue number of repo, not yet seeded, to session name, keeping its failures.
func (s *State) RetakeIssue(repo string, number int, session string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, tidx, ok := s.takenIssueLocked(repo, number)
	if !ok || s.IssueTriggers[idx].Taken[tidx].Seeded {
		return false, nil
	}
	taken := &s.IssueTriggers[idx].Taken[tidx]
	previousSession, previousIncarnation := taken.Session, taken.Incarnation
	taken.Session, taken.Incarnation = session, ""
	return true, s.saveOrRevertLocked(func() { taken.Session, taken.Incarnation = previousSession, previousIncarnation })
}

// IssueTriggerState is the issue trigger record of one repository: a watch per filter
// and the bounded list of issues already taken, newest last.
type IssueTriggerState struct {
	Repo    string                `json:"repo"`
	Watches map[string]IssueWatch `json:"watches,omitempty"`
	Taken   []TakenIssue          `json:"taken,omitempty"`
}

// IssueTriggerRepo returns a copy of the trigger record of repo, zero when it has none.
func (s *State) IssueTriggerRepo(repo string) IssueTriggerState {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.issueTriggerIndexLocked(repo)
	if !ok {
		return IssueTriggerState{}
	}
	record := s.IssueTriggers[idx]
	record.Watches = maps.Clone(record.Watches)
	record.Taken = slices.Clone(record.Taken)
	return record
}

// AdvanceIssueWatch replaces the watch of filter on repo with next only when it still
// holds expected, and reports whether it did. A tick that read the repository while
// another one advanced it gets false and writes nothing.
func (s *State) AdvanceIssueWatch(repo, filter string, expected, next IssueWatch) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.issueTriggerIndexLocked(repo)
	if !ok {
		if !sameWatch(IssueWatch{}, expected) {
			return false, nil
		}
		previous := s.IssueTriggers
		s.IssueTriggers = append(s.IssueTriggers, IssueTriggerState{Repo: repo, Watches: map[string]IssueWatch{filter: next}})
		return true, s.saveOrRevertLocked(func() { s.IssueTriggers = previous })
	}
	record := &s.IssueTriggers[idx]
	if !sameWatch(record.Watches[filter], expected) {
		return false, nil
	}
	previousWatches := maps.Clone(record.Watches)
	if record.Watches == nil {
		record.Watches = make(map[string]IssueWatch)
	}
	record.Watches[filter] = next
	return true, s.saveOrRevertLocked(func() { s.IssueTriggers[idx].Watches = previousWatches })
}

// ClaimIssue records that issue number of repo opens session, and reports false when
// the issue was already taken. The oldest taken issues drop out past the bound.
func (s *State) ClaimIssue(repo string, number int, session string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.issueTriggerIndexLocked(repo)
	if ok && slices.ContainsFunc(s.IssueTriggers[idx].Taken, func(taken TakenIssue) bool { return taken.Number == number }) {
		return false, nil
	}
	if !ok {
		previous := s.IssueTriggers
		s.IssueTriggers = append(s.IssueTriggers, IssueTriggerState{Repo: repo})
		takeIssueLocked(&s.IssueTriggers[len(s.IssueTriggers)-1], number, session)
		return true, s.saveOrRevertLocked(func() { s.IssueTriggers = previous })
	}
	previousTaken := slices.Clone(s.IssueTriggers[idx].Taken)
	takeIssueLocked(&s.IssueTriggers[idx], number, session)
	return true, s.saveOrRevertLocked(func() { s.IssueTriggers[idx].Taken = previousTaken })
}

func takeIssueLocked(record *IssueTriggerState, number int, session string) {
	record.Taken = append(record.Taken, TakenIssue{Number: number, Session: session, At: time.Now()})
	if overflow := len(record.Taken) - maxTakenIssues; overflow > 0 {
		record.Taken = slices.Delete(record.Taken, 0, overflow)
	}
}

// SetIssueTasks records the task boxes read from the body of issue number of repo, or does nothing when no session took it.
func (s *State) SetIssueTasks(repo string, number, checked, total int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.issueTriggerIndexLocked(repo)
	if !ok {
		return nil
	}
	takenIdx := slices.IndexFunc(s.IssueTriggers[idx].Taken, func(taken TakenIssue) bool { return taken.Number == number })
	if takenIdx < 0 {
		return nil
	}
	taken := &s.IssueTriggers[idx].Taken[takenIdx]
	if taken.Read && taken.Checked == checked && taken.Total == total {
		return nil
	}
	previous := *taken
	taken.Read, taken.Checked, taken.Total = true, checked, total
	return s.saveOrRevertLocked(func() { s.IssueTriggers[idx].Taken[takenIdx] = previous })
}

// ReleaseIssue forgets that issue number of repo was taken, after its session failed
// to open, so the next read can take it again.
func (s *State) ReleaseIssue(repo string, number int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.issueTriggerIndexLocked(repo)
	if !ok {
		return nil
	}
	record := &s.IssueTriggers[idx]
	kept := slices.DeleteFunc(slices.Clone(record.Taken), func(taken TakenIssue) bool { return taken.Number == number })
	if len(kept) == len(record.Taken) {
		return nil
	}
	return setAndSaveLocked(s, &record.Taken, kept)
}

func (s *State) issueTriggerIndexLocked(repo string) (int, bool) {
	for idx := range s.IssueTriggers {
		if s.IssueTriggers[idx].Repo == repo {
			return idx, true
		}
	}
	return 0, false
}

func sameWatch(a, b IssueWatch) bool {
	return a.Since.Equal(b.Since) && a.Revision == b.Revision
}

// SessionNamed reports whether a session with this name is recorded, which marks an issue already linked to one.
func (s *State) SessionNamed(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			return true
		}
	}
	return false
}

// IssueClaim is an issue that a session opened, with its task boxes as last read when Read is set.
type IssueClaim struct {
	Repo    string
	Number  int
	Session string
	Read    bool
	Checked int
	Total   int
}

// IssueClaimOf returns the most recent issue claim that session took, if any.
func (s *State) IssueClaimOf(session string) (IssueClaim, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var latest IssueClaim
	var latestAt time.Time
	found := false
	for _, record := range s.IssueTriggers {
		for _, taken := range record.Taken {
			if taken.Session != session || (found && taken.At.Before(latestAt)) {
				continue
			}
			latest, latestAt, found = claimOf(record.Repo, taken), taken.At, true
		}
	}
	return latest, found
}

// IssueClaims returns every issue claim of every repository.
func (s *State) IssueClaims() []IssueClaim {
	s.mu.Lock()
	defer s.mu.Unlock()
	var claims []IssueClaim
	for _, record := range s.IssueTriggers {
		for _, taken := range record.Taken {
			claims = append(claims, claimOf(record.Repo, taken))
		}
	}
	return claims
}

func claimOf(repo string, taken TakenIssue) IssueClaim {
	return IssueClaim{Repo: repo, Number: taken.Number, Session: taken.Session, Read: taken.Read, Checked: taken.Checked, Total: taken.Total}
}
