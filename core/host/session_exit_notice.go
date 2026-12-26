package host

import (
	"errors"
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func (h *hub) failureNotice(sess state.Session, stage supervisor.Stage, cause error) (contracts.Notice, bool) {
	if stage == supervisor.StageExited {
		return h.exitNotice(sess, cause)
	}
	return contracts.Notice{Code: sessionFailureCode(stage), Args: []contracts.Arg{contracts.Text(clitext.ParamName, sess.Name), contracts.Text(clitext.ParamDetail, cause.Error())}}, true
}

func (h *hub) exitNotice(sess state.Session, cause error) (contracts.Notice, bool) {
	name := sess.Name
	command := h.shells.take(name)
	h.st.ClearCheckRun(name)
	var ceiling *supervisor.MemoryCeilingError
	if errors.As(cause, &ceiling) {
		return memoryCeilingNotice(sess, ceiling, command), true
	}
	lang := h.sessionLanguageSource(name)()
	detail, err := h.messages.Text(lang, clitext.SessionBridgeExited, clitext.Params{clitext.ParamName: name, clitext.ParamDetail: cause.Error()})
	if err != nil {
		slog.Error("session exit notice not rendered", "session", name, "err", err)
		return contracts.Notice{}, false
	}
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text(clitext.ParamDetail, detail)}}, true
}

func memoryCeilingNotice(sess state.Session, ceiling *supervisor.MemoryCeilingError, command string) contracts.Notice {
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
