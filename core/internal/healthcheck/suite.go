package healthcheck

import (
	"context"
	"log/slog"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

const rtkReuse = 5 * time.Minute

// Request is one health question. Deep also asks what costs a call, Watching comes from a client that asks again every few seconds, and Origin is the remote of the checkout it was asked from.
type Request struct {
	Deep     bool
	Watching bool
	Origin   string
}

// Suite is the health checks of one daemon. It keeps the answers it may reuse from one request to the next.
type Suite struct {
	needs   Needs
	answers *probeCache
	forges  []watchedForge
	rtk     func() health.RTK
}

type probeRun = func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Measured)

// New returns the checks of the daemon needs describes.
func New(needs Needs) *Suite {
	return &Suite{
		needs:   needs,
		answers: newProbeCache(needs.Now),
		forges:  watchedForges(needs.Forges, needs.Now),
		rtk:     reusedFor(rtkReuse, needs.Now, needs.RTK),
	}
}

// Run answers one request with a snapshot of every service.
func (s *Suite) Run(ctx context.Context, request Request) health.Snapshot {
	probedAt := s.needs.Now()
	checks, elapsed := health.Runner{Now: s.needs.Now}.Run(ctx, s.probes(request), request.Deep)
	return health.Snapshot{Daemon: s.needs.Daemon, ProbedAt: probedAt, Elapsed: elapsed, Checks: checks, CompactStack: slices.Clone(s.needs.Compactors), Language: s.configuredLanguage()}
}

func (s *Suite) configuredLanguage() string {
	if s.needs.Language == nil {
		return ""
	}
	setting, err := s.needs.Language()
	if err != nil {
		slog.Warn("health: language configuration unreadable", "err", err)
		return ""
	}
	return setting
}

func (s *Suite) probes(request Request) []health.Probe {
	return slices.Concat(
		[]health.Probe{daemonProbe(s.needs.Daemon)},
		configProbes(s.needs.ConfigIgnored),
		s.keyProbes(),
		s.answers.memoAll(gatewayProbes(s.needs.LiveGateways)),
		s.answers.memoAll(s.backendProbes()),
		s.answers.memoAll(memoryProbes(s.needs.RemoteMemory)),
		forgeProbes(s.forges, request),
		[]health.Probe{selfToolsProbe(s.needs.SelfTools(), s.needs.AskSelfTools)},
		interfaceProbes(s.needs.Interfaces()),
		[]health.Probe{rtkProbe(s.rtk())},
		s.answers.memoAll(connectorProbes(s.needs.Connectors)),
		s.answers.memoAll(compactionProbes(s.needs.Compactors, s.needs.Compactions(), compactionKey)),
	)
}

func reports(report contracts.ProbeReport) probeRun {
	return func(context.Context, bool) (contracts.ProbeReport, health.Measured) {
		return report, health.Measured{}
	}
}

func unexpected(err error) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", err.Error())}}
}
