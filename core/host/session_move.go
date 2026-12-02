package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbMove         = "move"
	paramMoveHost    = "host"
	moveRestartGrace = 5 * time.Second
)

var (
	errMoveNoName         = errors.New("name the session to move with --name")
	errMoveNoHost         = errors.New("name the host to move the session to with --host")
	errMoveSameHost       = errors.New("the session already runs on that host: name another host to move it")
	errMoveBusy           = errors.New("the session is in a turn or has messages waiting: move it between two turns")
	errMoveFailed         = errors.New("the session move stopped and the session stays on its origin host")
	errMoveScratch        = errors.New("a scratch session has no worktree to move")
	errMoveRunDir         = errors.New("the session runs in a subdirectory of its worktree: that layout cannot move yet")
	errMoveNotGit         = errors.New("the destination project is not a git repository: nothing to carry the session into")
	errMoveDestinationDir = errors.New("the destination created a worktree at another path than the one the move expects")
	errMoveHandoffRefused = errors.New("the destination did not take the conversation handoff")
)

type moveTarget struct {
	origin      sessionmove.Origin
	destination sessionmove.Target
	worktree    string
}

type moveDeps struct {
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	reserve     func(ctx context.Context, host string) (*state.HostSlot, error)
	claim       func(session string) (func(), bool)
	sides       func(ctx context.Context, sess state.Session, destination string) (moveTarget, error)
	setMoved    func(name, host, worktree, token string) error
	restart     func(sess state.Session) error
	handoff     func(ctx context.Context, name string) bool
}

func sessionMoveCmd(cliMessages *clitext.Messages, lang languageSource, store *state.State, placer hostPlacer, sessions *sessionTable, sup supervisorRestarter, partDir string) contracts.Cmd {
	return sessionMoveVerb(moveDeps{
		cliMessages: cliMessages,
		lang:        lang,
		store:       store,
		reserve: func(ctx context.Context, host string) (*state.HostSlot, error) {
			if host == "" {
				return state.NoHostSlot(), nil
			}
			return placer.admit(ctx, host)
		},
		claim: sessions.claimIdle,
		sides: func(_ context.Context, sess state.Session, destination string) (moveTarget, error) {
			return placer.moveTargetFor(sess, destination)
		},
		setMoved: store.SetMovedSession,
		restart: func(sess state.Session) error {
			return sup.RestartWithin(sess, moveRestartGrace)
		},
		handoff: func(ctx context.Context, name string) bool {
			return manager.DeliverHandoff(ctx, sessions.Seed, state.TranscriptPath(partDir, name), name)
		},
	})
}

type supervisorRestarter interface {
	RestartWithin(sess state.Session, grace time.Duration) error
}

func sessionMoveVerb(deps moveDeps) contracts.Cmd {
	return contracts.New(nsSession, verbMove).
		Help(clitext.CmdHelpSessionMove).
		Param(paramName, clitext.CmdParamSessionMoveName, true).
		Param(paramMoveHost, clitext.CmdParamSessionMoveHost, true).
		Do(cli.Handler(deps.run))
}

func (d moveDeps) run(ctx context.Context, input contracts.Input) (string, error) {
	name := strings.TrimSpace(input.Get(paramName))
	if name == "" {
		return "", errMoveNoName
	}
	destination := strings.TrimSpace(input.Get(paramMoveHost))
	if destination == "" {
		return "", errMoveNoHost
	}
	if destination == state.LocalHost {
		destination = ""
	}
	sess, ok := d.store.FindSession(name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	if sess.Host == destination {
		return "", errMoveSameHost
	}
	if destination != "" {
		host, ok := d.store.FindHost(destination)
		if !ok {
			return "", unknownHost(d.store, destination)
		}
		if err := checkProject(host, sess.Project); err != nil {
			return "", err
		}
	}
	release, idle := d.claim(name)
	if !idle {
		return "", errMoveBusy
	}
	defer release()
	slot, err := d.reserve(ctx, destination)
	if err != nil {
		return "", err
	}
	defer slot.Release()
	target, err := d.sides(ctx, sess, destination)
	if err != nil {
		return "", err
	}
	resume := sess.Vendor == contracts.VendorClaude && sess.ResumeToken != ""
	outcome, err := sessionmove.Run(ctx, sessionmove.Plan{
		Origin:      target.origin,
		Destination: target.destination,
		Token:       sess.ResumeToken,
		Resume:      resume,
		Commit:      d.commit(sess, destination, target.worktree, resume),
	})
	if err != nil {
		return "", moveFailure(err)
	}
	return d.reply(name, destination, outcome, sess), nil
}

func (d moveDeps) commit(sess state.Session, destination, worktree string, resume bool) func(context.Context) error {
	token := sess.ResumeToken
	if !resume {
		token = ""
	}
	return func(ctx context.Context) error {
		if err := d.setMoved(sess.Name, destination, worktree, token); err != nil {
			return err
		}
		moved, _ := d.store.FindSession(sess.Name)
		restartErr := d.restart(moved)
		if restartErr == nil && !resume && !d.handoff(ctx, sess.Name) {
			restartErr = errMoveHandoffRefused
		}
		if restartErr == nil {
			return nil
		}
		if revertErr := d.setMoved(sess.Name, sess.Host, sess.Worktree, sess.ResumeToken); revertErr != nil {
			return &moveStateError{cause: errors.Join(restartErr, revertErr)}
		}
		return errors.Join(restartErr, d.restart(sess))
	}
}

type moveStateError struct {
	cause error
}

func (e *moveStateError) Error() string {
	return fmt.Sprintf("the session stays registered on the destination and its origin is intact, but the daemon could not record the return to the origin: repair the session entry by hand (%v)", e.cause)
}

func (e *moveStateError) Unwrap() []error {
	return []error{sessionmove.ErrStateAtDestination, e.cause}
}

type moveStoppedError struct {
	stage *sessionmove.StageError
}

func (e *moveStoppedError) Error() string {
	text := fmt.Sprintf("%s: %s: %v", errMoveFailed, e.stage.Stage, e.stage.Err)
	if e.stage.Partial() {
		text += fmt.Sprintf(" (the destination may hold a partial copy: remove it by hand, cleanup: %v)", e.stage.Cleanup)
	}
	return text
}

func (e *moveStoppedError) Unwrap() []error {
	return []error{errMoveFailed, e.stage}
}

func moveFailure(err error) error {
	var stage *sessionmove.StageError
	if !errors.As(err, &stage) {
		return err
	}
	return &moveStoppedError{stage: stage}
}

func (p hostPlacer) moveTargetFor(sess state.Session, destination string) (moveTarget, error) {
	if sess.Worktree == "" {
		return moveTarget{}, errMoveScratch
	}
	if sess.Dir != "" && sess.Dir != sess.Worktree {
		return moveTarget{}, errMoveRunDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return moveTarget{}, err
	}
	origin, err := p.moveEndAt(sess.Host, sess.Project, sess.Name, sess.Worktree, home, false)
	if err != nil {
		return moveTarget{}, err
	}
	destinationDir, err := p.sessionDirOn(destination, sess.Project, sess.Name)
	if err != nil {
		return moveTarget{}, err
	}
	target, err := p.moveEndAt(destination, sess.Project, sess.Name, destinationDir, home, true)
	if err != nil {
		return moveTarget{}, err
	}
	return moveTarget{origin: origin, destination: target, worktree: destinationDir}, nil
}

type moveEnd interface {
	sessionmove.Origin
	sessionmove.Target
}

func (p hostPlacer) moveEndAt(hostName, project, name, dir, home string, create bool) (moveEnd, error) {
	if hostName == "" {
		return p.localMoveEnd(project, name, dir, home, create), nil
	}
	host, remote, err := p.resolve(hostName)
	if err != nil {
		return nil, err
	}
	transport, err := sshRunner(p.messages, p.lang, p.warn, p.layout, host)
	if err != nil {
		return nil, err
	}
	repo := manager.RepoFor(host.Workspace, project)
	end := sessionmove.RemoteWorktree{
		Run:      transport,
		Bin:      host.Bin,
		Repo:     repo,
		Instance: p.local.InstanceID(),
		Dir:      dir,
		Remove: func(ctx context.Context) error {
			return remote.RemoveAt(ctx, repo, dir, true)
		},
	}
	if create {
		end.Create = func(ctx context.Context) error {
			return createAt(ctx, dir, func(ctx context.Context) (string, error) {
				return remote.Create(ctx, repo, name, "")
			})
		}
	}
	return end, nil
}

func (p hostPlacer) localMoveEnd(project, name, dir, home string, create bool) sessionmove.LocalWorktree {
	repo := manager.RepoFor(p.st.WorkspaceRoot(), project)
	end := sessionmove.LocalWorktree{
		Dir:  dir,
		Home: home,
		Remove: func(ctx context.Context, path string) error {
			return p.local.RemoveAt(ctx, repo, path, true)
		},
	}
	if create {
		end.Create = func(ctx context.Context) error {
			return createAt(ctx, dir, func(ctx context.Context) (string, error) {
				return p.local.Create(ctx, repo, name, "")
			})
		}
	}
	return end
}

func (p hostPlacer) sessionDirOn(hostName, project, name string) (string, error) {
	if hostName == "" {
		return p.local.Path(manager.RepoFor(p.st.WorkspaceRoot(), project), name), nil
	}
	host, remote, err := p.resolve(hostName)
	if err != nil {
		return "", err
	}
	return remote.Path(manager.RepoFor(host.Workspace, project), name), nil
}

func createAt(ctx context.Context, want string, create func(context.Context) (string, error)) error {
	path, err := create(ctx)
	if err != nil {
		return err
	}
	if path == "" {
		return errMoveNotGit
	}
	if path != want {
		return withDetail(errMoveDestinationDir, fmt.Sprintf("%s, expected %s", path, want))
	}
	return nil
}

func (d moveDeps) reply(name, destination string, outcome sessionmove.Outcome, sess state.Session) string {
	lang := namedSessionLanguage(d.store, sess.Name, d.lang())
	text := replyText(d.cliMessages, lang)
	host := destination
	if host == "" {
		host = state.LocalHost
	}
	key := clitext.Key(clitext.SessionMoved)
	if !outcome.Resumed {
		key = clitext.Key(clitext.SessionMovedNoResume)
	}
	out := text.Text(key, clitext.Params{clitext.ParamName: name, clitext.ParamHost: host})
	if outcome.OriginLeft != nil {
		out += "\n" + text.Text(clitext.SessionMoveOriginLeft, clitext.Params{clitext.ParamName: name, clitext.ParamErr: outcome.OriginLeft.Error()})
	}
	return out
}
