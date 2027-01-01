package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/schedule/scheduler"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination/coordinationcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

type serving struct {
	coordinator *coordination.Coordinator
	schedules   *scheduler.Scheduler
	health      *healthcheck.Suite
	launcher    sessionstore.Launcher
	bridges     bridgeRestarter
	seeds       func() oneShotSeedRuntime
	admitRead   func(ctx context.Context, session string) error
	mentions    mention.Resolver
}

func (h *hub) serving(coordinator *coordination.Coordinator, schedules *scheduler.Scheduler, suite *healthcheck.Suite) serving {
	return serving{
		coordinator: coordinator,
		schedules:   schedules,
		health:      suite,
		launcher:    h,
		bridges:     h.presence,
		seeds:       h.seeds.runtime,
		admitRead:   h.door.admitTranscriptRead,
		mentions:    h.mentions.route,
	}
}

func (s serving) commandedCoordinator() (coordinationcmd.Coordinator, error) {
	if s.coordinator == nil {
		return nil, errCoordinationNoCoordinator
	}
	return s.coordinator, nil
}

func (s serving) coordination(session string) (coordination.View, bool) {
	if s.coordinator == nil {
		return coordination.View{}, false
	}
	return s.coordinator.View(session)
}

func (s serving) seedForwarder(layout RuntimeLayout) seedCommandForwarder {
	if s.coordinator != nil {
		return nil
	}
	return forwarderFor(layout)
}

func (s serving) fireSchedule(ctx context.Context, name string) error {
	if s.schedules == nil {
		return &scheduler.NoDaemonError{Name: name}
	}
	return s.schedules.Fire(ctx, name)
}

func (s serving) checkHealth(ctx context.Context, request healthcheck.Request) (health.Snapshot, error) {
	if s.health == nil {
		return health.Snapshot{}, errHealthNotReady
	}
	return s.health.Run(ctx, request), nil
}
