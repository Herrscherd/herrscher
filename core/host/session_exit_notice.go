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
	return contracts.Notice{Code: sessionFailureCode(stage), Args: []contracts.Arg{contracts.Text(nameParam, name), contracts.Text(detailParam, cause.Error())}}, true
}

func (h *hub) exitNotice(name string, cause error) (contracts.Notice, bool) {
	lang := h.sessionLanguageSource(name)()
	key, params := exitMessage(name, cause)
	detail, err := h.cliMessages.Text(lang, key, params)
	if err != nil {
		slog.Error("session exit notice not rendered", "session", name, "err", err)
		return contracts.Notice{}, false
	}
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text(detailParam, detail)}}, true
}

func exitMessage(name string, cause error) (clitext.Key, clitext.Params) {
	var ceiling *supervisor.MemoryCeilingError
	if errors.As(cause, &ceiling) {
		if ceiling.Bounded {
			return clitext.SessionMemoryCeilingLimit, clitext.Params{clitext.ParamName: name, clitext.ParamLimit: strconv.FormatUint(ceiling.Limit, 10)}
		}
		return clitext.SessionMemoryCeiling, clitext.Params{clitext.ParamName: name}
	}
	return clitext.SessionBridgeExited, clitext.Params{clitext.ParamName: name, clitext.ParamDetail: cause.Error()}
}
