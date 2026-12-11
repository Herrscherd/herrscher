package host

import (
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func jsonDataResult[Item any](rows []Item) (contracts.Result, error) {
	if rows == nil {
		rows = []Item{}
	}
	buf, err := json.Marshal(rows)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(buf)), nil
}
