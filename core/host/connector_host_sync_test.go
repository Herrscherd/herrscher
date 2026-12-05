package host

import (
	"testing"
)

func TestRunSyncOnNilHostReturns(t *testing.T) {
	var host *connectorHost
	host.runSync(t.Context(), func(string, error) { t.Fatal("reported on a nil host") })
}
