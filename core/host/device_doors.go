package host

import (
	"context"
	"net"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
)

type deviceChannels struct {
	hub *hub
}

func (c deviceChannels) ServeCommands(ctx context.Context, conn net.Conn, device devicelink.Identity) {
	malformed := func(ctx context.Context) { c.hub.devices.Malformed(ctx, device) }
	server := daemonsocket.Server{Commands: c.hub.deviceCommands(device), CancelOnHangUp: true, OnMalformed: malformed}
	server.Answer(ctx, conn)
}

func (c deviceChannels) MayWatchEvents(principal authz.Principal) bool {
	return c.hub.door.mayWatchEvents(c.hub.door.gate().Identified(principal))
}

func (c deviceChannels) AttachEvents(conn net.Conn, lost func()) (func(), <-chan struct{}) {
	return c.hub.sessions.events.Attach(conn, lost)
}

func deviceSettings(cfg config.Config) devicelink.Settings {
	return devicelink.Settings{Listen: cfg.DeviceListen, TailnetPort: cfg.DeviceTailscale.Port, Announce: cfg.DeviceAnnounceEnabled()}
}

func deviceListenConfigured(messages *clitext.Messages) func() (bool, error) {
	return func() (bool, error) {
		cfg, err := loadHubConfig(messages, "")
		if err != nil {
			return false, err
		}
		return deviceSettings(cfg).Configured(), nil
	}
}

func mountDevices(reg *cli.Registry, messages *clitext.Messages, options Options, store *state.State) error {
	family, err := devicescmd.Family(devicescmd.Needs{
		Messages:    messages,
		Lang:        options.live.Get,
		Desk:        devices.NewDesk(store, time.Now),
		Assignments: accessview.Of(store).Assignments,
		Listening:   deviceListenConfigured(messages),
		Announcer:   options.announcer,
	})
	if err != nil {
		return err
	}
	return reg.MountNative(family)
}
