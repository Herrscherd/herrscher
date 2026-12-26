package state

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

// ErrAccountChanged reports an account change refused because the session changed while the change was being decided.
var ErrAccountChanged = errors.New("the session changed while its account was being set, so nothing was recorded: rerun the command")

// SetResumeToken records the backend resume token for the named session,
// persisting only when it changes. Turns report the same id, so this avoids
// rewriting state.json every turn. A missing session or an unchanged token is a
// no-op.
func (s *State) SetResumeToken(name, token string) error {
	return s.setSessionField(name, func(sess *Session) *string { return &sess.ResumeToken }, token)
}

// MemoryRoots answers which project and agent this session files what it learns
// under. A memory root wins over the placement field of the same name: Project
// may be steering the session into a workspace sub-directory and Agent may be
// demanding an isolated worktree, and neither says where knowledge goes. Every
// path that scopes memory (the supervisor spawning a bridge, the daemon running
// a one-shot seed) asks here, so the two cannot drift.
func (s Session) MemoryRoots() (string, string) {
	project, agent := s.MemoryProject, s.MemoryAgent
	if project == "" {
		project = s.Project
	}
	if agent == "" {
		agent = s.Agent
	}
	return project, agent
}

// SetProjectPinned records the memory project a session settled on and marks it
// chosen, so no later turn re-opens the question. Mirrors SetResumeToken's
// locking and persistence: a missing session, or a project already pinned to the
// same value, is a no-op rather than a rewrite of state.json.
func (s *State) SetProjectPinned(name, project string) error {
	var refusal error
	err := s.commit(func() (func(), bool) {
		revert, changed, pinErr := s.pinSessionLocked(name, project)
		refusal = pinErr
		return revert, changed
	})
	if refusal != nil {
		return refusal
	}
	return err
}

func (s *State) pinSessionLocked(name, project string) (func(), bool, error) {
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return nil, false, nil
	}
	sess := &s.Sessions[idx]
	if sess.MemoryProject == project && sess.ProjectPinned {
		return nil, false, nil
	}
	if err := s.requireProjectPinLocked(*sess, project); err != nil {
		return nil, false, err
	}
	previousProject, previousID, previousPinned := sess.MemoryProject, sess.MemoryProjectID, sess.ProjectPinned
	sess.MemoryProject, sess.MemoryProjectID, sess.ProjectPinned = project, s.projectIDOfLocked(project), true
	revert := func() {
		if idx, ok := s.sessionIndexLocked(name); ok {
			sess := &s.Sessions[idx]
			if sess.MemoryProject == project && sess.ProjectPinned {
				sess.MemoryProject, sess.MemoryProjectID, sess.ProjectPinned = previousProject, previousID, previousPinned
			}
		}
	}
	return revert, true, nil
}

// SessionMayPinProject reports whether the session's person may move it to project.
func (s *State) SessionMayPinProject(session, project string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return true
	}
	return s.requireProjectPinLocked(s.Sessions[idx], project) == nil
}

func (s *State) requireProjectPinLocked(sess Session, project string) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return nil
	}
	return s.requireRoleAtLocked(idx, sessionActorLocked(sess), projects.RoleWrite)
}

// SetPausedReason records why a session halted; the zero reason clears it, resuming the session.
func (s *State) SetPausedReason(name string, reason pause.Reason) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			if s.Sessions[idx].PausedReason == reason {
				return nil
			}
			return setAndSaveLocked(s, &s.Sessions[idx].PausedReason, reason)
		}
	}
	return nil
}

// HoldPausedReason records reason only when the session has no pause yet, so a budget pause keeps its own reason.
func (s *State) HoldPausedReason(name string, reason pause.Reason) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			if s.Sessions[idx].PausedReason != 0 {
				return nil
			}
			return setAndSaveLocked(s, &s.Sessions[idx].PausedReason, reason)
		}
	}
	return nil
}

// LiftPausedReason clears the pause only while it still holds reason, so a budget pause set meanwhile survives.
func (s *State) LiftPausedReason(name string, reason pause.Reason) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			if s.Sessions[idx].PausedReason != reason {
				return nil
			}
			return setAndSaveLocked(s, &s.Sessions[idx].PausedReason, 0)
		}
	}
	return nil
}

// SetBudget persists the budget caps and paused reason for the named session
// in one write. Mirrors SetResumeToken/SetPausedReason's locking + persistence.
// Used by session set-budget so raising a cap (which clears PausedReason)
// survives restart. A missing session is a no-op.
func (s *State) SetBudget(name string, costCap float64, tokenCap uint64, cohortCostCap float64, cohortTokenCap uint64, pausedReason pause.Reason) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		sess := &s.Sessions[idx]
		previous := *sess
		sess.CostCap = costCap
		sess.TokenCap = tokenCap
		sess.CohortCostCap = cohortCostCap
		sess.CohortTokenCap = cohortTokenCap
		sess.PausedReason = pausedReason
		if err := s.saveLocked(); err != nil {
			*sess = previous
			return err
		}
		return nil
	}
	return nil
}

// SetCompactPercent stores a session's automatic compaction threshold, nil dropping the override so the config default applies. It returns false when no session matches name.
func (s *State) SetCompactPercent(name string, percent *int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		return true, setAndSaveLocked(s, &s.Sessions[idx].CompactPercent, percent)
	}
	return false, nil
}

// AccountRecord is what an account change read from a session; the setters write only while the session still holds it.
type AccountRecord struct {
	Host        string
	Account     string
	ResumeToken string
}

// AccountRecordOf returns the account record of sess.
func AccountRecordOf(sess Session) AccountRecord {
	return AccountRecord{Host: sess.Host, Account: sess.Account, ResumeToken: sess.ResumeToken}
}

func (r AccountRecord) holds(sess *Session) bool {
	return sess.Host == r.Host && sess.Account == r.Account && sess.ResumeToken == r.ResumeToken
}

// SetAccount sets a session account profile, dropping its resume token and interrupted-turn mark when fresh; false when no session matches, and [ErrAccountChanged] when the session no longer holds read.
func (s *State) SetAccount(name string, read AccountRecord, account string, fresh bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		sess := &s.Sessions[idx]
		if !read.holds(sess) {
			return true, ErrAccountChanged
		}
		previous := *sess
		sess.Account = account
		if fresh {
			sess.ResumeToken = ""
			sess.InterruptedTurn = ""
		}
		if err := s.saveLocked(); err != nil {
			*sess = previous
			return true, err
		}
		return true, nil
	}
	return false, nil
}

// SetAccountCarried sets a session's account and the resume token of the conversation carried there in one save, and drops the interrupted-turn mark of the conversation it leaves. It returns [ErrAccountChanged] when the session no longer holds read.
func (s *State) SetAccountCarried(name string, read AccountRecord, account, token string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		sess := &s.Sessions[idx]
		if !read.holds(sess) {
			return true, ErrAccountChanged
		}
		previous := *sess
		sess.Account = account
		sess.ResumeToken = token
		sess.InterruptedTurn = ""
		if err := s.saveLocked(); err != nil {
			*sess = previous
			return true, err
		}
		return true, nil
	}
	return false, nil
}

// SetBackendTarget re-points a live session's backend: it rewrites Vendor, the
// opaque Cmd string (which carries model+effort) and ModelID. The resume token and
// the interrupted-turn mark are backend-specific, so they are cleared only when the
// vendor changes; a model change inside the same vendor keeps the conversation. The
// caller restarts the supervised child so the new values take effect. A failed
// save restores the session as it was in memory. Returns false when no session
// matches name, and the persistence error when the new target could not be
// written.
func (s *State) SetBackendTarget(name, vendor, cmd, modelID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		sess := &s.Sessions[idx]
		previous := *sess
		sess.Vendor = vendor
		sess.Cmd = cmd
		sess.ModelID = modelID
		if vendor != previous.Vendor {
			sess.ResumeToken = ""
			sess.InterruptedTurn = ""
		}
		if err := s.saveLocked(); err != nil {
			*sess = previous
			return true, err
		}
		return true, nil
	}
	return false, nil
}

// SetArchived sets a session's archived flag and persists only on change. An
// unknown name is a no-op (best-effort, mirrors SetResumeToken).
func (s *State) SetArchived(name string, archived bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			if s.Sessions[idx].Archived == archived {
				return nil
			}
			return s.setArchivedLocked(&s.Sessions[idx], archived)
		}
	}
	return nil
}

// SetSessionApprovals changes one session's approval mode and persists.
func (s *State) SetSessionApprovals(name, mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			return setAndSaveLocked(s, &s.Sessions[idx].Approvals, mode)
		}
	}
	return fmt.Errorf("%w: %q", errNoSession, name)
}

// SetSessionLanguage stores the language a session answers in and persists it.
func (s *State) SetSessionLanguage(name, lang string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			return true, setAndSaveLocked(s, &s.Sessions[idx].Language, lang)
		}
	}
	return false, nil
}

// SetSoulFingerprint records the fingerprint of the soul a session was given, found false when no session has that name.
func (s *State) SetSoulFingerprint(name, fingerprint string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, nil
	}
	return true, setAndSaveLocked(s, &s.Sessions[idx].SoulFingerprint, fingerprint)
}

// SetSessionCmd stores the launch command of the named session, which carries its effort, and keeps its resume token. It reports false when no session has the name.
func (s *State) SetSessionCmd(name, cmd string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, nil
	}
	return true, setAndSaveLocked(s, &s.Sessions[idx].Cmd, cmd)
}

// SetSessionTitle stores the title of the named session and persists it only when it changes. It reports false when no session has the name.
func (s *State) SetSessionTitle(name string, title SessionTitle) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, nil
	}
	if s.Sessions[idx].Title == title.String() {
		return true, nil
	}
	return true, setAndSaveLocked(s, &s.Sessions[idx].Title, title.String())
}

// RecordPullRequest stores the pull request a session opened, all its fields at once. A session
// that already records a pull request is refused with [forge.ErrPullRequestRecorded].
func (s *State) RecordPullRequest(name string, record forge.PullRequestRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	if recorded := s.Sessions[idx].PullRequest; recorded != 0 {
		return fmt.Errorf("%w: %d", forge.ErrPullRequestRecorded, recorded)
	}
	return s.writePullRequestLocked(idx, record)
}

// RefreshPullRequest replaces the state, draft flag and URL of the pull request a session
// records, after the forge was read again. A record for another number is refused with
// [forge.ErrPullRequestMismatch].
func (s *State) RefreshPullRequest(name string, record forge.PullRequestRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	if recorded := s.Sessions[idx].PullRequest; recorded != record.Number {
		return fmt.Errorf("%w: %d", forge.ErrPullRequestMismatch, recorded)
	}
	return s.writePullRequestLocked(idx, record)
}

// ClaimPullRequestEnd marks the end of the session pull request as announced, once per pull request.
func (s *State) ClaimPullRequestEnd(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, fmt.Errorf("%w: %q", errNoSession, name)
	}
	sess := &s.Sessions[idx]
	if !sess.PullRequestRecord().Ended() || sess.PullRequestEndNotified == sess.PullRequest {
		return false, nil
	}
	previous := sess.PullRequestEndNotified
	sess.PullRequestEndNotified = sess.PullRequest
	if err := s.saveLocked(); err != nil {
		sess.PullRequestEndNotified = previous
		return false, err
	}
	return true, nil
}

func (s *State) sessionIndexLocked(name string) (int, bool) {
	for idx := range s.Sessions {
		if s.Sessions[idx].Name == name {
			return idx, true
		}
	}
	return 0, false
}

func (s *State) writePullRequestLocked(idx int, record forge.PullRequestRecord) error {
	previous := s.Sessions[idx].PullRequestRecord()
	record.Review = previous.Review
	if previous.SameAs(record) {
		return nil
	}
	setSessionPullRequest(&s.Sessions[idx], record)
	if err := s.saveLocked(); err != nil {
		setSessionPullRequest(&s.Sessions[idx], previous)
		return err
	}
	return nil
}

// ReservePullRequest marks the named session as having a pull request being
// opened, so a second open for it is refused until ReleasePullRequest runs.
func (s *State) ReservePullRequest(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.openingPR[name] {
		return forge.ErrPullRequestOpening
	}
	if s.openingPR == nil {
		s.openingPR = make(map[string]bool)
	}
	s.openingPR[name] = true
	return nil
}

// ReleasePullRequest clears the reservation ReservePullRequest made for name.
func (s *State) ReleasePullRequest(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.openingPR, name)
}
