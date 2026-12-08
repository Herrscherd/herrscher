package main

import (
	"log/slog"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/usage"
)

const usageSubdir = "usage"

type tally struct {
	turns  int
	input  int64
	tokens int64
	usd    float64
}

func (t tally) minus(earlier tally) tally {
	return tally{
		turns:  t.turns - earlier.turns,
		input:  t.input - earlier.input,
		tokens: t.tokens - earlier.tokens,
		usd:    t.usd - earlier.usd,
	}
}

func (t tally) spend() spend {
	return spend{tokens: t.tokens, usd: t.usd}
}

func newLedger(dir string) usage.Ledger {
	return usage.Ledger{Dir: dir, Now: time.Now, Log: slog.New(slog.DiscardHandler)}
}

func readTally(stateDir string) (tally, error) {
	ledger := newLedger(filepath.Join(stateDir, usageSubdir))
	records, err := ledger.Records(usage.Range24h)
	var total tally
	for i := range records {
		record := records[i]
		total.turns++
		prompt := record.In + record.CacheRead + record.CacheCreate
		total.input += prompt
		total.tokens += prompt + record.Out
		total.usd += record.Cost
	}
	if err != nil {
		return total, messageError{key: msgErrUsageLedger, cause: err}
	}
	return total, nil
}
