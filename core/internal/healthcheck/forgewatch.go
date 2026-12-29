package healthcheck

import (
	"context"
	"maps"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/health"
)

const (
	forgeRefreshEvery = 5 * time.Minute
	repoRetryEvery    = time.Minute
)

type forgeWatch struct {
	now     func() time.Time
	turn    chan struct{}
	answers map[string]forgeAnswer
	refused map[string]repoRefusal
}

type forgeAnswer struct {
	at       time.Time
	report   contracts.ProbeReport
	measured health.Measured
}

type repoRefusal struct {
	at   time.Time
	name string
	err  error
}

func newForgeWatch(now func() time.Time) *forgeWatch {
	return &forgeWatch{now: now, turn: make(chan struct{}, 1), answers: make(map[string]forgeAnswer), refused: make(map[string]repoRefusal)}
}

func (w *forgeWatch) memo(run probeRun, origin string) probeRun {
	return func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Measured) {
		select {
		case w.turn <- struct{}{}:
		case <-ctx.Done():
			return contracts.ProbeReport{}, health.Measured{}
		}
		defer func() { <-w.turn }()
		w.dropExpired()
		if answer, kept := w.answers[origin]; kept {
			return answer.report, answer.measured
		}
		report, measured := run(ctx, deep)
		if ctx.Err() == nil && readInFull(measured) {
			w.answers[origin] = forgeAnswer{at: w.now(), report: report, measured: measured}
		}
		return report, measured
	}
}

func (w *forgeWatch) repoAccess(probe repoProbe) repoProbe {
	return func(ctx context.Context, codeForge forge.Forge, host contracts.ForgeHost, origin string) (string, *forge.RepoPermission, error) {
		if refusal, held := w.refused[origin]; held {
			return refusal.name, nil, refusal.err
		}
		name, permission, err := probe(ctx, codeForge, host, origin)
		if err != nil && ctx.Err() == nil {
			w.refused[origin] = repoRefusal{at: w.now(), name: name, err: err}
		}
		return name, permission, err
	}
}

func (w *forgeWatch) dropExpired() {
	now := w.now()
	maps.DeleteFunc(w.answers, func(_ string, answer forgeAnswer) bool { return now.Sub(answer.at) >= forgeRefreshEvery })
	maps.DeleteFunc(w.refused, func(_ string, refusal repoRefusal) bool { return now.Sub(refusal.at) >= repoRetryEvery })
}

func readInFull(measured health.Measured) bool {
	return measured.Forge != nil && measured.Forge.RepoErr == ""
}
