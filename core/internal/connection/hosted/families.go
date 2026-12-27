package hosted

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
)

// SyncStopWait is how long a stop waits for the syncs before it goes on without them.
const SyncStopWait = 30 * time.Second

// Families are the connector families the daemon runs. A nil Families runs none.
type Families struct {
	byName map[string]*Family
}

// NewFamilies returns the families of running.
func NewFamilies(running []*Family) *Families {
	byName := make(map[string]*Family, len(running))
	for _, family := range running {
		byName[family.name] = family
	}
	return &Families{byName: byName}
}

func (f *Families) sorted() []*Family {
	if f == nil {
		return nil
	}
	families := make([]*Family, 0, len(f.byName))
	for _, name := range slices.Sorted(maps.Keys(f.byName)) {
		families = append(families, f.byName[name])
	}
	return families
}

// Names lists the families in order.
func (f *Families) Names() []string {
	families := f.sorted()
	names := make([]string, 0, len(families))
	for _, family := range families {
		names = append(names, family.name)
	}
	return names
}

// Services lists the services of the families, in the order of their names.
func (f *Families) Services() []connectors.Service {
	families := f.sorted()
	services := make([]connectors.Service, 0, len(families))
	for _, family := range families {
		services = append(services, family.needs.Service)
	}
	return services
}

// Forge returns the service of the family that signs in to the forge, and false when none does.
func (f *Families) Forge() (connectors.Service, bool) {
	if f == nil {
		return connectors.Service{}, false
	}
	family, found := f.byName[forgeport.Family()]
	if !found {
		return connectors.Service{}, false
	}
	return family.needs.Service, true
}

// ForgeConnections lists the instances signed in to the forge.
func (f *Families) ForgeConnections(ctx context.Context) ([]connectors.ForgeConnection, error) {
	service, found := f.Forge()
	if !found {
		return nil, nil
	}
	return service.ForgeConnections(ctx)
}

// RunSyncs keeps the instances of every family in sync until ctx ends and each sync has returned.
func (f *Families) RunSyncs(ctx context.Context, log *slog.Logger) {
	var running sync.WaitGroup
	for _, family := range f.sorted() {
		running.Go(func() {
			family.needs.Service.RunSyncs(ctx, func(instance string, err error) {
				log.Warn("connector sync failed", "family", family.name, "instance", instance, "err", err)
			})
		})
	}
	running.Wait()
}

// AwaitSyncs waits at most wait for stopped, and returns one *connectors.SyncStopError for each sync still running then.
func (f *Families) AwaitSyncs(stopped <-chan struct{}, wait time.Duration) []error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-stopped:
		return nil
	case <-timer.C:
	}
	var stuck []error
	services := f.Services()
	for index := range services {
		for _, instance := range services[index].SyncingInstances() {
			stuck = append(stuck, &connectors.SyncStopError{Instance: instance})
		}
	}
	return stuck
}

// RunNotifies gives the operator what the instances ask of them until ctx ends, and keeps trying to take back what could not be.
func (f *Families) RunNotifies(ctx context.Context, log *slog.Logger, gateways Gateways) {
	var running sync.WaitGroup
	for _, family := range f.sorted() {
		running.Go(func() { family.runNotifies(ctx, log.With("family", family.name), gateways) })
		if period := family.needs.Service.Connector().NotifyEvery(); period > 0 {
			running.Go(func() { family.retryEvery(ctx, period) })
		}
	}
	running.Wait()
}

// WithdrawLeft takes back what the previous run left in front of the operator, and tells them about what cannot be.
func (f *Families) WithdrawLeft(ctx context.Context, gateways Gateways) {
	for _, family := range f.sorted() {
		family.withdrawLeft(ctx, gateways)
	}
}
