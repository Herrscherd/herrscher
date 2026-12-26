package manager

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func (h *Handler) sessionCloseRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	var out contracts.Result
	err := GuardClose(ctx, name, func() error {
		var closeErr error
		out, closeErr = h.closeNamed(ctx, name, input.Bool("force"))
		return closeErr
	})
	return out, err
}

func (h *Handler) closeNamed(ctx context.Context, name string, force bool) (contracts.Result, error) {
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	if sharedErr := h.refuseSharedFolder(sess); sharedErr != nil {
		return contracts.Result{}, sharedErr
	}
	wtRoot, repoRoot, err := h.worktreesOn(sess.Host)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := h.sup.StopWithin(name, supervisorGrace); err != nil {
		return contracts.Result{}, err
	}
	repo := projects.RepoDirectory(repoRoot, sess.RepoName())
	retire := h.planRetirement(ctx, name)
	if err := h.removeWorkspace(ctx, wtRoot, repo, sess, force); err != nil {
		if !closeRecordedUnsaved(ctx, name) {
			h.warnIfFailed(h.sup.StartWithin(sess, supervisorGrace), "start "+name)
		}
		return contracts.Result{}, err
	}
	note := h.tidyChannel(ctx, sess)
	if err := h.persisted(func() error { return h.removeSession(sess) }); err != nil {
		return contracts.Result{}, sessionCloseUnsavedError(h.messages, h.currentLanguage(), name, err)
	}
	note += h.retireProjectionOf(ctx, name)
	if retire != nil {
		if text := retire(ctx); text != "" {
			note += "\n" + text
		}
	}
	h.warnIfFailed(h.persisted(func() error { return participants.Remove(participants.Path(h.partDir, name)) }), "remove participants of "+name)
	h.warnIfFailed(h.persisted(func() error { return transcripts.Remove(transcripts.Path(h.partDir, name)) }), "remove transcript of "+name)
	h.folds.Forget(transcripts.Path(h.partDir, name))
	h.warnIfFailed(rtk.RemoveCondensed(h.partDir, name), "remove condensed output of "+name)
	if note != "" {
		return contracts.DataResult(h.text(clitext.SessionClosed, clitext.Params{clitext.ParamName: name}) + note), nil
	}
	return contracts.NoticeResult(sessionNotice(contracts.CodeSessionClosed, name)), nil
}

func (h *Handler) refuseSharedFolder(sess state.Session) error {
	holder, shared := h.folderHolder(sess.Name, worktree.Placement{Host: sess.Host, Path: sess.Worktree})
	if !shared {
		return nil
	}
	params := clitext.Params{clitext.ParamName: strconv.Quote(sess.Name), clitext.ParamOwner: strconv.Quote(holder.Name), clitext.ParamPath: strconv.Quote(sess.Worktree), clitext.ParamFrom: strconv.Quote(holder.Worktree), clitext.ParamFile: h.st.Path()}
	return h.failure(clitext.HostErrWorkspaceShared, params, ErrWorkspaceShared)
}

func (h *Handler) removeWorkspace(ctx context.Context, worktrees Worktrees, repo string, sess state.Session, force bool) error {
	switch {
	case sess.Worktree == "":
		return nil
	case sess.Scratch:
		return worktrees.RemoveScratchAt(repo, sess.Worktree)
	}
	err := worktrees.RemoveAt(ctx, repo, sess.Worktree, force)
	if err == nil || errors.Is(err, worktree.ErrOutsideRoot) {
		return err
	}
	return newDirtyWorktreeError(sess.Name, h.keptBranch(ctx, worktrees, sess.Worktree), err)
}

func (h *Handler) keptBranch(ctx context.Context, worktrees Worktrees, path string) string {
	branch, err := worktree.SessionBranch(ctx, worktrees, path)
	if err != nil {
		h.log.Warn("worktree branch unreadable", "path", path, "err", err)
	}
	return branch
}

func (h *Handler) sessionArchiveRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	if err := h.sup.StopWithin(name, supervisorGrace); err != nil {
		return contracts.Result{}, err
	}
	note := h.tidyChannel(ctx, sess)
	if err := h.persisted(func() error { return h.st.SetArchived(name, true) }); err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
	}
	if kept := len(h.st.ParkedTurns(name)); kept > 0 {
		note += "\n" + h.text(clitext.SessionArchiveKept, clitext.Params{clitext.ParamCount: kept})
	}
	return contracts.DataResult(h.text(clitext.SessionArchived, clitext.Params{clitext.ParamName: name}) + note), nil
}

func (h *Handler) sessionRenameRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	raw, ok := input.Lookup("to")
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingTo, nil, ErrMissingTo)
	}
	target := slug.Of(raw)
	if target == "" {
		return contracts.Result{}, &cli.InvalidValueError{Field: nameParam, Value: raw, Hint: "use letters, digits, - or _ (max 64, no /, spaces or ..)"}
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	if target == name {
		return contracts.DataResult(h.text(clitext.SessionRenameSameName, clitext.Params{clitext.ParamName: name})), nil
	}
	if _, taken := h.st.FindSession(target); taken {
		return contracts.Result{}, &SessionExistsError{Name: target}
	}
	if err := h.sup.StopWithin(name, supervisorGrace); err != nil {
		return contracts.Result{}, err
	}
	unrecorded := closeRecordedUnsaved(ctx, name)
	if err := h.persisted(func() error { return h.st.RenameSession(name, target) }); err != nil {
		if !unrecorded {
			h.warnIfFailed(h.sup.StartWithin(sess, supervisorGrace), "start "+name)
		}
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
	}
	note := h.retireProjectionOf(ctx, name)
	if err := h.persisted(func() error {
		return state.MoveSessionFile(transcripts.Path(h.partDir, name), transcripts.Path(h.partDir, target))
	}); err != nil {
		note += "\n" + h.text(clitext.SessionTranscriptLeft, clitext.Params{clitext.ParamName: quoted(name)}) + h.causeDetail(err)
	}
	h.folds.Forget(transcripts.Path(h.partDir, name))
	if err := h.persisted(func() error {
		return state.MoveSessionFile(participants.Path(h.partDir, name), participants.Path(h.partDir, target))
	}); err != nil {
		note += "\n" + h.text(clitext.SessionParticipantsLeft, clitext.Params{clitext.ParamName: quoted(name)}) + h.causeDetail(err)
	}
	if sc := scheduleOwning(h.st.SnapshotSchedules(), name); sc != "" {
		note += "\n" + h.text(clitext.SessionScheduleOwnsSession, clitext.Params{clitext.ParamSchedule: quoted(sc), clitext.ParamName: quoted(name)})
	}
	sess.Name = target
	if !unrecorded {
		h.warnIfFailed(h.sup.StartWithin(sess, supervisorGrace), "start "+target)
	}
	return contracts.DataResult(h.text(clitext.SessionRenamed, clitext.Params{clitext.ParamName: name, clitext.ParamTo: target}) + note), nil
}

func (h *Handler) resumeSlot(ctx context.Context, sess state.Session) (*state.HostSlot, error) {
	if !sess.Archived {
		return state.NoHostSlot(), nil
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return nil, h.projectFault(sess.Project, err)
	}
	if err := h.projectFault(sess.Project, h.st.RequireSessionProjectRole(sess.Name, actor, projects.RoleWrite)); err != nil {
		return nil, err
	}
	if err := h.checkProjectOn(sess.Host, sess.Project); err != nil {
		return nil, err
	}
	return h.checkHostReady(ctx, sess.Host)
}

func quoted(value string) string {
	return fmt.Sprintf("%#q", value)
}

func scheduleOwning(schedules []schedule.Schedule, session string) string {
	for i := range schedules {
		sched := schedules[i]
		if sched.Agent != "" && schedule.SessionName(sched) == session {
			return sched.Name
		}
	}
	return ""
}

// ClaimResumedWorkdir reserves the local worktree of an archived session before it is resumed, and gives the zero claim
// when there is nothing local to reserve.
func (h *Handler) ClaimResumedWorkdir(sess state.Session) (worktree.Claim, error) {
	if !sess.Archived || sess.Host != "" || sess.Scratch || sess.Worktree == "" {
		return worktree.Claim{}, nil
	}
	worktrees, _, err := h.worktreesOn(sess.Host)
	if err != nil {
		return worktree.Claim{}, err
	}
	return h.reserveWorktree(worktrees, sess.Name, sess.Worktree)
}

func (h *Handler) sessionResumeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	if err := refuseResume(ctx, name); err != nil {
		return contracts.Result{}, err
	}
	release, startErr := h.claimStart(name)
	if startErr != nil {
		return contracts.Result{}, startErr
	}
	defer release()
	claim, claimErr := h.ClaimResumedWorkdir(sess)
	if claimErr != nil {
		return contracts.Result{}, claimErr
	}
	defer claim.Release()
	if err := h.admitWorkdir(sess); err != nil {
		return contracts.Result{}, err
	}
	place, readyErr := h.resumeSlot(ctx, sess)
	if readyErr != nil {
		return contracts.Result{}, readyErr
	}
	defer place.Release()
	if err := h.persisted(func() error { return h.st.ResumeSessionInSlot(name, place) }); err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
	}
	sess.Archived = false
	h.warnIfFailed(h.sup.StartWithin(sess, supervisorGrace), "start "+name)
	return contracts.DataResult(h.text(clitext.SessionResumed, clitext.Params{clitext.ParamName: name})), nil
}
