package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbMove         = "move"
	paramMoveHost    = "host"
	moveRestartGrace = 5 * time.Second
)

var (
	errMoveNoName           = errors.New("name the session to move with --name")
	errMoveNoHost           = errors.New("name the host to move the session to with --host")
	errMoveSameHost         = errors.New("the session already runs on that host: name another host to move it")
	errMoveBusy             = errors.New("the session is in a turn or has messages waiting: move it between two turns")
	errMoveTransportUnwired = errors.New("moving a session between machines needs the remote transport, which is not wired yet")
	errMoveFailed           = errors.New("the session move stopped and the session stays on its origin host")
)

type moveTarget struct {
	origin      sessionmove.Side
	destination sessionmove.Side
	worktree    string
}

type moveDeps struct {
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	reserve     func(ctx context.Context, host string) (*state.HostSlot, error)
	claim       func(session string) (func(), bool)
	sides       func(ctx context.Context, sess state.Session, destination string) (moveTarget, error)
	restart     func(sess state.Session) error
}

func sessionMoveCmd(cliMessages *clitext.Messages, lang languageSource, store *state.State, placer hostPlacer, sessions *sessionTable, sup supervisorRestarter) contracts.Cmd {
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
		sides: func(context.Context, state.Session, string) (moveTarget, error) {
			return moveTarget{}, errMoveTransportUnwired
		},
		restart: func(sess state.Session) error {
			return sup.RestartWithin(sess, moveRestartGrace)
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
	return func(context.Context) error {
		if err := d.store.SetMovedSession(sess.Name, destination, worktree, token); err != nil {
			return err
		}
		moved, _ := d.store.FindSession(sess.Name)
		restartErr := d.restart(moved)
		if restartErr == nil {
			return nil
		}
		revertErr := d.store.SetMovedSession(sess.Name, sess.Host, sess.Worktree, sess.ResumeToken)
		return errors.Join(restartErr, revertErr, d.restart(sess))
	}
}

func moveFailure(err error) error {
	var stage *sessionmove.StageError
	if !errors.As(err, &stage) {
		return err
	}
	detail := fmt.Sprintf("%s: %v", stage.Stage, stage.Err)
	if stage.Partial {
		detail += " (the destination may hold a partial copy: remove it by hand)"
	}
	return withDetail(errMoveFailed, detail)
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
