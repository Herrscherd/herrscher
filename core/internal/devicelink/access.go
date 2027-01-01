package devicelink

import (
	"context"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const commandDrainWait = 10 * time.Second

var (
	// ErrAccessUnconfigured reports that the configuration names no device door, so there is none to open.
	ErrAccessUnconfigured = localized.NewSentinel(clitext.HostFaultGatewayAccessUnconfigured, "no device door is configured: set deviceListen or deviceTailscale in the configuration, then switch the access on again")
	// ErrAccessStopped reports that the daemon is stopping and opens no device door.
	ErrAccessStopped = localized.NewSentinel(clitext.HostFaultGatewayAccessStopped, "the daemon is stopping and opens no device door")
)

// Switch is the operator's setting of the device doors, kept across restarts.
type Switch interface {
	DeviceAccessEnabled() bool
	ChangeDeviceAccess(enabled bool) error
}

// Status is what the device doors are, as the operator reads them.
type Status struct {
	Configured bool
	Enabled    bool
	Listen     string
	Routes     Routes
}

// Best returns the route that devices reach the daemon by first, and false while no door is open.
func (s Status) Best() (Route, bool) {
	for _, route := range s.Routes.Routes {
		if route.Kind != RouteSSH && len(route.Addresses) > 0 {
			return route, true
		}
	}
	return Route{}, false
}

// Access opens and closes the device doors as the operator switches them, and keeps the local network announcement in step.
type Access struct {
	mu        sync.Mutex
	messages  *clitext.Messages
	plan      Plan
	store     Store
	switches  Switch
	clock     func() time.Time
	announcer *Announcer
	attend    func(opened *openDoors)
	current   *openDoors
	ended     bool
	lifetimes sync.WaitGroup
}

type openDoors struct {
	doors   *Doors
	gate    *commandGate
	drained chan struct{}
}

// NewAccess prepares the device doors of plan without opening them.
func NewAccess(messages *clitext.Messages, plan Plan, store Store, switches Switch, clock func() time.Time) *Access {
	return &Access{
		messages:  messages,
		plan:      plan,
		store:     store,
		switches:  switches,
		clock:     clock,
		announcer: newAnnouncer(store, plan.settings.Announce, nil, startMulticastAnnouncement),
	}
}

// Start opens the doors when the operator left them switched on and the configuration names one.
func (a *Access) Start(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.switches.DeviceAccessEnabled() || !a.plan.settings.Configured() {
		return nil
	}
	return a.openLocked(ctx)
}

// Serve answers the devices of the open doors until ctx ends. The channel closes once every door has released its connections.
func (a *Access) Serve(ctx context.Context, channels Channels) <-chan struct{} {
	a.mu.Lock()
	a.attend = a.attendant(ctx, channels)
	if a.current != nil {
		a.attend(a.current)
	}
	a.mu.Unlock()
	finished := make(chan struct{})
	go func() {
		<-ctx.Done()
		a.mu.Lock()
		a.ended = true
		a.mu.Unlock()
		a.lifetimes.Wait()
		close(finished)
	}()
	return finished
}

// Set switches the device doors on or off and keeps the switch across restarts. Turning them on is refused when no door can open, and the switch then stays off.
func (a *Access) Set(ctx context.Context, enabled bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !enabled {
		if err := a.switches.ChangeDeviceAccess(false); err != nil {
			return err
		}
		a.closeLocked()
		return nil
	}
	if err := a.openLocked(ctx); err != nil {
		return err
	}
	if err := a.switches.ChangeDeviceAccess(true); err != nil {
		a.closeLocked()
		return err
	}
	return nil
}

// Close stops the device doors without changing the switch.
func (a *Access) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeLocked()
}

// Status reports the switch, whether the configuration names a door, and the routes that are open.
func (a *Access) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Status{
		Configured: a.plan.settings.Configured(),
		Enabled:    a.switches.DeviceAccessEnabled(),
		Listen:     a.plan.settings.Listen,
		Routes:     a.routesLocked(),
	}
}

// Routes returns the ways a device reaches the daemon now, which are only the ssh route while no door is open.
func (a *Access) Routes() Routes {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.routesLocked()
}

// Announcer returns the announcement on the local network, which follows the direct door as it opens and closes.
func (a *Access) Announcer() *Announcer {
	return a.announcer
}

func (a *Access) routesLocked() Routes {
	if a.current == nil {
		return routesOf(nil, nil)
	}
	return a.current.doors.Routes()
}

func (a *Access) openLocked(ctx context.Context) error {
	if a.current != nil {
		return nil
	}
	if !a.plan.settings.Configured() {
		return ErrAccessUnconfigured
	}
	if a.ended {
		return ErrAccessStopped
	}
	opened, err := Open(ctx, a.messages, a.plan, a.store, a.clock)
	if err != nil {
		return err
	}
	a.announcer.setZone(opened.directZone())
	a.current = &openDoors{doors: opened, gate: newCommandGate(), drained: make(chan struct{})}
	if a.attend != nil {
		a.attend(a.current)
	}
	return nil
}

func (a *Access) attendant(ctx context.Context, channels Channels) func(opened *openDoors) {
	return func(opened *openDoors) {
		serving, stop := context.WithCancel(ctx)
		released := opened.doors.Serve(serving, gatedChannels{Channels: channels, gate: opened.gate})
		a.lifetimes.Add(1)
		go func() {
			defer a.lifetimes.Done()
			select {
			case <-opened.drained:
			case <-released:
			}
			stop()
			<-released
		}()
	}
}

func (a *Access) closeLocked() {
	current := a.current
	if current == nil {
		return
	}
	a.current = nil
	a.announcer.setZone(nil)
	current.doors.Close()
	current.gate.close()
	go func() {
		defer close(current.drained)
		current.gate.drain(commandDrainWait)
	}()
}
