package host

import (
	"errors"
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func (h *hub) failureNotice(name string, stage supervisor.Stage, cause error) (contracts.Notice, bool) {
	if stage == supervisor.StageExited {
		return h.exitNotice(name, cause)
	}
	return contracts.Notice{Code: sessionFailureCode(stage), Args: []contracts.Arg{contracts.Text(clitext.ParamName, name), contracts.Text(clitext.ParamDetail, cause.Error())}}, true
}

func (h *hub) exitNotice(name string, cause error) (contracts.Notice, bool) {
	var ceiling *supervisor.MemoryCeilingError
	if errors.As(cause, &ceiling) {
		return memoryCeilingNotice(name, ceiling), true
	}
	lang := h.sessionLanguageSource(name)()
	detail, err := h.cliMessages.Text(lang, clitext.SessionBridgeExited, clitext.Params{clitext.ParamName: name, clitext.ParamDetail: cause.Error()})
	if err != nil {
		slog.Error("session exit notice not rendered", "session", name, "err", err)
		return contracts.Notice{}, false
	}
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text(clitext.ParamDetail, detail)}}, true
}

func memoryCeilingNotice(name string, ceiling *supervisor.MemoryCeilingError) contracts.Notice {
	if ceiling.Bounded {
		return contracts.Notice{Code: contracts.CodeMemoryCeilingLimit, Args: []contracts.Arg{contracts.Text(clitext.ParamName, name), contracts.Text(clitext.ParamLimit, strconv.FormatUint(ceiling.Limit, 10))}}
	}
	return contracts.Notice{Code: contracts.CodeMemoryCeiling, Args: []contracts.Arg{contracts.Text(clitext.ParamName, name)}}
}
