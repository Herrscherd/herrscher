package host

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type grantedToday struct {
	Granted int `json:"granted"`
}

func approveGrantedRun(hostState *state.State) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(grantedText(hostState, time.Now(), input.JSON))
	}
}

func grantedText(store *state.State, now time.Time, asJSON bool) (string, error) {
	today := grantedToday{Granted: store.ApprovalsOn(now)}
	if asJSON {
		body, err := json.Marshal(today)
		return string(body), err
	}
	return strconv.Itoa(today.Granted), nil
}
