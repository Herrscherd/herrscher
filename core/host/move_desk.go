package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/movecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/localized"
)

const moveRestartGrace = 5 * time.Second

type supervisorRestarter interface {
	RestartWithin(sess supervisor.Session, grace time.Duration) error
}

type moveAssembly struct {
	messages   *clitext.Messages
	lang       languageSource
	store      *state.State
	sessions   *sessionTable
	supervisor supervisorRestarter
	placer     hostPlacer
	accounts   hostAccountsReader
	partDir    string
	approvals  *approvaldesk.Desk
}

type hostAccountsReader interface {
	AccountsOf(ctx context.Context, name string) (fleet.HostAccounts, error)
}

func newSessionMover(lifetime context.Context, assembly moveAssembly) *relocation.Mover {
	seat := movingSessions{
		messages:   assembly.messages,
		language:   languageOfSessions(assembly.store, assembly.lang),
		store:      assembly.store,
		supervisor: assembly.supervisor,
		partDir:    assembly.partDir,
		claim:      assembly.sessions.ClaimIdle,
		courier:    courierOf(assembly.sessions),
	}
	return relocation.New(lifetime, relocation.Needs{
		Sessions:        seat,
		Hosts:           moveHosts{hostPlacer: assembly.placer, accounts: assembly.accounts},
		Turns:           assembly.sessions,
		CheckWriter:     seat.checkWriter,
		PostponedFailed: seat.reportPostponed,
		ApprovalPending: awaitingApproval(assembly.approvals),
		Uncommitted:     sessionmove.ReadUncommitted,
	})
}

func sessionMoveCmd(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, mover movecmd.Mover) contracts.LeafNode {
	return movecmd.Leaf(name, movecmd.Needs{
		Messages:  messages,
		Mover:     mover,
		Language:  languageOfSessions(store, lang),
		LocalHost: fleet.Local,
		Explain: func(lang i18n.Language, refusal error) error {
			return LocalizeError(messages, lang, refusal)
		},
	})
}

func awaitingApproval(desk *approvaldesk.Desk) func(session string) bool {
	return func(session string) bool {
		if desk == nil {
			return false
		}
		waiting := desk.Waiting()
		for index := range waiting {
			if waiting[index].Session == session {
				return true
			}
		}
		return false
	}
}

type movingSessions struct {
	messages   *clitext.Messages
	language   func(session string) i18n.Language
	store      *state.State
	supervisor supervisorRestarter
	partDir    string
	claim      func(session string) (func(), bool)
	courier    lifecycle.Courier
}

func (m movingSessions) Find(name string) (relocation.Session, error) {
	sess, err := m.recorded(name)
	if err != nil {
		return relocation.Session{}, err
	}
	return relocation.Session{
		Name:        sess.Name,
		Host:        sess.Host,
		Project:     sess.Project,
		Repo:        sess.RepoName(),
		Worktree:    sess.Worktree,
		RunDir:      sess.Dir,
		Backend:     sess.Vendor,
		Account:     sess.Account,
		ResumeToken: sess.ResumeToken,
	}, nil
}

func (m movingSessions) recorded(name string) (state.Session, error) {
	sess, found := m.store.FindSession(name)
	if !found {
		return state.Session{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	return sess, nil
}

func (m movingSessions) Settle(name string, place relocation.Place) error {
	return m.store.SetMovedSession(name, place.Host, place.Worktree, place.ResumeToken)
}

func (m movingSessions) Restart(name string) error {
	sess, err := m.recorded(name)
	if err != nil {
		return err
	}
	return m.supervisor.RestartWithin(sessionstore.Supervised(sess), moveRestartGrace)
}

func (m movingSessions) ClaimIdle(name string) (func(), bool) {
	return m.claim(name)
}

func (m movingSessions) HandOver(ctx context.Context, name string) bool {
	return m.courier.Carry(ctx, name, transcripts.Last(m.store.Log(), transcripts.Path(m.partDir, name), lifecycle.HandoffDepth), lifecycle.HandoffFull)
}

func (m movingSessions) checkWriter(ctx context.Context, session string) error {
	actor, err := m.store.ActorOfPrincipal(authz.PrincipalFrom(ctx).ID)
	if err != nil {
		return err
	}
	return projectRoleFault(m.store.RequireSessionProjectRole(session, actor, projects.RoleWrite))
}

func (m movingSessions) reportPostponed(ctx context.Context, request relocation.Request, cause error) {
	host := hostLabel(request.Host)
	lang := i18n.Resolve(m.language(request.Session))
	m.store.Log().Warn("session move deferred to the end of its turn failed", "session", request.Session, "host", host, "err", cause)
	reason := localized.CauseError(LocalizeError(m.messages, lang, cause).Error())
	notice := m.messages.CausedText(lang, reason, clitext.SessionMoveDeferredFailed, clitext.Params{
		clitext.ParamName: request.Session,
		clitext.ParamHost: host,
	})
	if !m.courier.Deliver(ctx, request.Session, notice) {
		m.store.Log().Warn("session move notice not delivered", "session", request.Session)
	}
}

func projectRoleFault(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, projects.ErrRole), errors.Is(err, projects.ErrNotMember):
		return fmt.Errorf("%w: %w", errProjectRoleTooLow, err)
	}
	return err
}

func projectHostFault(err error) error {
	if errors.Is(err, projects.ErrHostUnknown) {
		return fmt.Errorf("%w: %w", errProjectHostDenied, err)
	}
	return err
}

func hostLabel(host string) string {
	if host == "" {
		return fleet.Local
	}
	return host
}

type moveHosts struct {
	hostPlacer

	accounts hostAccountsReader
}

func (h moveHosts) Allow(session relocation.Session, host string) error {
	if _, err := h.st.SessionProjectHost(session.Name, hostLabel(host)); err != nil {
		return projectHostFault(err)
	}
	if host == "" {
		return nil
	}
	registered, found := h.st.FindHost(host)
	if !found {
		return fleet.NotRegistered(h.st.SnapshotHosts(), host)
	}
	return registered.CheckProject(session.Project)
}

func (h moveHosts) AllowAccount(ctx context.Context, session relocation.Session, host string) error {
	if host == "" {
		return account.CheckChoice(ctx, account.Local{Vendor: session.Backend, Profiles: localProfiles(h.messages)}, session.Account)
	}
	return h.CheckAccount(ctx, host, session.Backend, session.Account)
}

func (h moveHosts) Reserve(ctx context.Context, host string) (func(), error) {
	if host == "" {
		return state.NoHostSlot().Release, nil
	}
	slot, err := h.takeSlot(func(reserve fleet.Reserve) error { return h.placement.Admit(ctx, host, reserve) })
	if err != nil {
		return nil, err
	}
	return slot.Release, nil
}

func (h moveHosts) Sides(session relocation.Session, host string) (relocation.Sides, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return relocation.Sides{}, err
	}
	side := moveSide{project: session.Repo, name: session.Name, dir: session.Worktree, home: home, backend: session.Backend}
	origin, err := h.moveEndAt(session.Host, side)
	if err != nil {
		return relocation.Sides{}, err
	}
	side.dir, err = h.sessionDirOn(host, session.Repo, session.Name)
	if err != nil {
		return relocation.Sides{}, err
	}
	side.create = true
	destination, err := h.moveEndAt(host, side)
	if err != nil {
		return relocation.Sides{}, err
	}
	return relocation.Sides{Origin: origin, Destination: destination, Worktree: side.dir}, nil
}

type moveEnd interface {
	sessionmove.Origin
	sessionmove.Target
}

type moveSide struct {
	project string
	name    string
	dir     string
	home    string
	backend string
	create  bool
}

func (h moveHosts) moveEndAt(hostName string, side moveSide) (moveEnd, error) {
	if hostName == "" {
		return h.localMoveEnd(side), nil
	}
	host, transport, err := h.placement.Reach(hostName)
	if err != nil {
		return nil, err
	}
	remote := h.newRemote(transport, host.Bin)
	repo := projects.RepoDirectory(host.Workspace, side.project)
	end := sessionmove.RemoteWorktree{
		Run:      transport,
		Bin:      host.Bin,
		Repo:     repo,
		Instance: h.local.InstanceID(),
		Dir:      side.dir,
		Backend:  side.backend,
		Remove: func(ctx context.Context) error {
			return remote.RemoveAt(ctx, repo, side.dir, true)
		},
	}
	if side.create {
		end.Create = func(ctx context.Context) error {
			return relocation.CreateAt(ctx, side.dir, func(ctx context.Context) (string, error) {
				return remote.Create(ctx, repo, side.name, "")
			})
		}
	}
	return end, nil
}

func (h moveHosts) localMoveEnd(side moveSide) sessionmove.LocalWorktree {
	repo := projects.RepoDirectory(h.st.WorkspaceRoot(), side.project)
	end := sessionmove.LocalWorktree{
		Dir:     side.dir,
		Home:    side.home,
		Backend: side.backend,
		Remove: func(ctx context.Context, path string) error {
			return h.local.RemoveAt(ctx, repo, path, true)
		},
	}
	if side.create {
		end.Create = func(ctx context.Context) error {
			return relocation.CreateAt(ctx, side.dir, func(ctx context.Context) (string, error) {
				return h.local.Create(ctx, repo, side.name, "")
			})
		}
	}
	return end
}

func (h moveHosts) sessionDirOn(hostName, project, name string) (string, error) {
	if hostName == "" {
		return h.local.Path(projects.RepoDirectory(h.st.WorkspaceRoot(), project), name), nil
	}
	host, remote, err := h.remoteOn(hostName)
	if err != nil {
		return "", err
	}
	return remote.Path(projects.RepoDirectory(host.Workspace, project), name), nil
}
