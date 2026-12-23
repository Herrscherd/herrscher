package host

import (
	"context"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type grantedToday struct {
	Granted int `json:"granted"`
}

func approveGrantedRun(hostState *state.State) approveRunner {
	return func(_ context.Context, _ contracts.Input) (contracts.Result, error) {
		return contracts.DataResult(grantedToday{Granted: hostState.ApprovalsOn(time.Now())}), nil
	}
}

func (today grantedToday) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return strconv.Itoa(today.Granted), nil
}
