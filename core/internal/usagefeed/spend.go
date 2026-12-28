package usagefeed

import (
	"log/slog"
	"time"
)

// SpentToday adds up what the sessions owns names have cost since the local midnight.
func SpentToday(partDir string, owns func(session string) bool) (float64, error) {
	ledger := LedgerIn(partDir, slog.Default())
	today := ledger.LocalNow()
	midnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	records, err := ledger.RecordsFrom(midnight)
	if err != nil {
		return 0, err
	}
	spent := 0.0
	for index := range records {
		if owns(records[index].Session) {
			spent += records[index].Cost
		}
	}
	return spent, nil
}
