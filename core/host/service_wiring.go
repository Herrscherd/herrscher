package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/core/service"
)

// ServiceConfig describes the service of this daemon on this computer, with the launch settings it reads and the time its bridges take to stop.
func ServiceConfig(messages *clitext.Messages) (service.Config, error) {
	return service.DefaultConfig(messages, service.Surroundings{
		Settings:    launchServiceSettings(),
		BridgeDrain: supervisor.DrainBound,
	})
}

func launchServiceSettings() []service.HostSetting {
	launches := scope.LaunchHelps()
	settings := make([]service.HostSetting, 0, len(launches))
	for _, launch := range launches {
		settings = append(settings, service.HostSetting{Env: launch.Env, Help: launch.Help})
	}
	return settings
}
