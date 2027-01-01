package host

import (
	"errors"
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type sessionFailures struct {
	messages  *clitext.Messages
	languages spokenLanguages
	records   sessionstore.Records
	shells    *shellWatch
	notices   *noticefeed.Feed
}

func newSessionFailures(store *state.State, sessions *sessionTable, languages spokenLanguages, shells *shellWatch) sessionFailures {
	return sessionFailures{
		messages:  sessions.messages,
		languages: languages,
		records:   sessionstore.Records{Store: store, Writes: sessions.persists},
		shells:    shells,
		notices:   sessions.notices,
	}
}

func (f sessionFailures) report(sess supervisor.Session, stage supervisor.Stage, cause error) {
	if stage == supervisor.StageWorkdir {
		f.holdWorkdirGone(sess.Name)
	}
	notice, ok := f.notice(sess, stage, cause)
	if !ok {
		return
	}
	f.notices.Announce(sess.Name, notice)
}

func (f sessionFailures) holdWorkdirGone(session string) {
	if err := f.records.Hold(session, pause.WorkdirGone); err != nil {
		slog.Warn("pause of a session whose folder is gone was not saved", "session", session, "err", err)
	}
}

func (f sessionFailures) notice(sess supervisor.Session, stage supervisor.Stage, cause error) (contracts.Notice, bool) {
	if stage == supervisor.StageExited {
		return f.exitNotice(sess, cause)
	}
	return contracts.Notice{Code: sessionFailureCode(stage), Args: []contracts.Arg{contracts.Text(clitext.ParamName, sess.Name), contracts.Text(clitext.ParamDetail, cause.Error())}}, true
}

func (f sessionFailures) exitNotice(sess supervisor.Session, cause error) (contracts.Notice, bool) {
	name := sess.Name
	command := f.shells.interrupted(name)
	var ceiling *supervisor.MemoryCeilingError
	if errors.As(cause, &ceiling) {
		return memoryCeilingNotice(sess, ceiling, command), true
	}
	detail, err := f.messages.Text(f.languages.ofSession(name), clitext.SessionBridgeExited, clitext.Params{clitext.ParamName: name, clitext.ParamDetail: cause.Error()})
	if err != nil {
		slog.Error("session exit notice not rendered", "session", name, "err", err)
		return contracts.Notice{}, false
	}
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text(clitext.ParamDetail, detail)}}, true
}

func memoryCeilingNotice(sess supervisor.Session, ceiling *supervisor.MemoryCeilingError, command string) contracts.Notice {
	args := []contracts.Arg{contracts.Text(clitext.ParamName, sess.Name)}
	if sess.Host != "" {
		args = append(args, contracts.Text(clitext.ParamHost, sess.Host))
	}
	if command != "" {
		args = append(args, contracts.Text(clitext.ParamCommand, command))
	}
	if ceiling.Bounded {
		args = append(args, contracts.Text(clitext.ParamLimit, strconv.FormatUint(ceiling.Limit, 10)))
		return contracts.Notice{Code: contracts.CodeMemoryCeilingLimit, Args: args}
	}
	return contracts.Notice{Code: contracts.CodeMemoryCeiling, Args: args}
}

func sessionFailureCode(stage supervisor.Stage) contracts.Code {
	switch stage {
	case supervisor.StagePrepare:
		return contracts.CodeSessionPrepareFailed
	case supervisor.StageWorkdir:
		return contracts.CodeSessionWorkdirGone
	case supervisor.StageLaunch:
		return contracts.CodeSessionLaunchFailed
	case supervisor.StageExited:
		return contracts.CodeUnexpected
	}
	return contracts.CodeSessionLaunchFailed
}
