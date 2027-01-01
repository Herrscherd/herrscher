package usagefeed

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/pulse"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	transcriptIndexFile = "transcripts.json"
	refreshEvery        = time.Minute
)

// LedgerIn is the ledger of the usage recorded beside the state part in partDir.
func LedgerIn(partDir string, log *slog.Logger) usage.Ledger {
	return usage.Ledger{Dir: statedir.UsageIn(partDir), Now: time.Now, Days: &usage.DayCache{}, Log: log}
}

func transcriptsIn(partDir string, log *slog.Logger) *usage.TranscriptIndex {
	return &usage.TranscriptIndex{Path: filepath.Join(statedir.UsageIn(partDir), transcriptIndexFile), Now: time.Now, Log: log}
}

// Needs is what the usage reports are read from.
type Needs struct {
	Messages      *clitext.Messages
	Store         *state.State
	PartDir       string
	Ledger        usage.Ledger
	Limits        *usage.LimitsCache
	Models        *modelcatalog.Discovery
	Prices        *usage.PriceSource
	DefaultVendor func() string
	Log           *slog.Logger
}

// NewReporter returns the reporter of what the sessions and the accounts of this machine use.
func NewReporter(needs Needs) *usage.Reporter {
	paying := newPayingAccounts(needs.Messages, needs.Models, needs.Store.SnapshotSessions)
	return usage.NewReporter(usage.Needs{
		Ledger:        needs.Ledger,
		Limits:        needs.Limits,
		Transcripts:   transcriptsIn(needs.PartDir, needs.Log),
		Prices:        needs.Prices,
		Targets:       paying.targets,
		Homes:         paying.homes,
		ProjectCounts: paying.projectCounts,
		AccountLabels: paying.accountLabels,
		DefaultVendor: needs.DefaultVendor,
		LinkedPerson:  needs.Store.LinkedPersonName,
		Log:           needs.Log,
	})
}

// Watch keeps the reports of reporter fresh until the function it returns has ended.
func Watch(ctx context.Context, reporter *usage.Reporter) func() {
	watchCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Go(func() {
		reporter.Refresh(watchCtx)
		pulse.Every(watchCtx, refreshEvery, reporter.Refresh)
	})
	running.Go(func() { reporter.Warm(watchCtx) })
	return func() {
		stop()
		running.Wait()
	}
}
