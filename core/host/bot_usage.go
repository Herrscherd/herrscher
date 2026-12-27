package host

import (
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func botDailySpend(partDir string, store *state.State, agentName, gateway string) (float64, error) {
	ledger := usageLedgerIn(partDir, slog.Default())
	today := ledger.LocalNow()
	midnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	records, err := ledger.RecordsFrom(midnight)
	if err != nil {
		return 0, err
	}
	spent := 0.0
	for index := range records {
		if botOwnsSession(store, records[index].Session, agentName, gateway) {
			spent += records[index].Cost
		}
	}
	return spent, nil
}

func botPending(store *state.State, approvals *approvaldesk.Desk, agentName, gateway string) int {
	if approvals == nil {
		return 0
	}
	pending := 0
	waiting := approvals.Waiting()
	for index := range waiting {
		if botOwnsSession(store, waiting[index].Session, agentName, gateway) {
			pending++
		}
	}
	return pending
}
