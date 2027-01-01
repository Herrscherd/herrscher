package ciloop

import (
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

// Notice tells that the checks of pull, the pull request of session, are red.
func (r Red) Notice(session string, pull forge.PullRequest) contracts.Notice {
	args := []contracts.Arg{
		contracts.Text(clitext.ParamName, session),
		contracts.Text(clitext.ParamNumber, strconv.Itoa(pull.Ref.Number())),
	}
	if r.Check != "" {
		args = append(args, contracts.Text(clitext.ParamCheck, termpaint.Escape(r.Check).String()))
	}
	if r.Counted {
		args = append(args, contracts.Text(clitext.ParamFailed, strconv.Itoa(r.Failed)), contracts.Text(clitext.ParamTotal, strconv.Itoa(r.Total)))
	}
	return contracts.Notice{Code: contracts.CodeSessionChecksRed, Args: args}
}
