package agenttools

import (
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/access/pluginwrites"
	"github.com/Herrscherd/herrscher/core/selftools"
)

// Measured returns what reports the tools a session gets from reg, their weight and the worktrees that lost them.
func Measured(reg *cli.Registry, configured config.Config, getenv func(string) string, drift *Drift) func() health.SelfTools {
	return func() health.SelfTools {
		asked := getenv(EnvSelfToolsExpose)
		if strings.TrimSpace(asked) == "" {
			asked = configured.SelfToolsExpose()
		}
		exposure, err := selftools.ParseExposure(asked)
		writes := pluginwrites.Resolve(getenv, configured)
		facts := health.SelfTools{
			Enabled:             enabled(getenv, configured),
			Exposure:            exposureName(exposure, err),
			Missing:             drift.missing(),
			PluginWrites:        writes.Policy.String(),
			PluginWritesUnknown: writes.Unknown,
			PluginWritesFrom:    writes.From,
		}
		specs, specsErr := reg.Specs(i18n.English)
		if specsErr != nil {
			slog.Warn("self tools: command help texts not fully rendered", "err", specsErr)
		}
		raw, encodeErr := json.Marshal(specs)
		if encodeErr != nil {
			return facts
		}
		tools, size, measureErr := selftools.Measure(raw, exposure)
		if measureErr != nil {
			slog.Warn("self tools: not measured", "err", measureErr)
			return facts
		}
		facts.Tools, facts.SchemaBytes = tools, size
		return facts
	}
}

func exposureName(exposure selftools.Exposure, err error) string {
	if err == nil && exposure == selftools.ExposureAll {
		return "all"
	}
	return "core"
}
