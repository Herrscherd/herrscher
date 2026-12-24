package host

import (
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// EnvPluginWrites names the variable that says how a session's agent role
// treats the verbs plugins contribute that are not declared read only: allow
// or ask. It wins over approvals.pluginWrites in config.json.
const EnvPluginWrites = "HERRSCHER_PLUGIN_WRITES"

type pluginWritesSetting struct {
	policy  config.PluginWrites
	unknown string
	from    string
}

func resolvePluginWrites(getenv func(string) string, configured config.Config) pluginWritesSetting {
	raw, from := strings.TrimSpace(getenv(EnvPluginWrites)), EnvPluginWrites
	if raw == "" {
		raw, from = strings.TrimSpace(configured.PluginWrites()), config.PluginWritesKey
	}
	policy, err := config.ParsePluginWrites(raw)
	if err != nil {
		return pluginWritesSetting{policy: policy, unknown: raw, from: from}
	}
	return pluginWritesSetting{policy: policy}
}

func (s pluginWritesSetting) healthFacts(facts health.SelfTools) health.SelfTools {
	facts.PluginWrites, facts.PluginWritesUnknown, facts.PluginWritesFrom = s.policy.String(), s.unknown, s.from
	return facts
}

func withPluginWrites(verb authz.Verb, policy config.PluginWrites) authz.Verb {
	if policy == config.PluginWritesAsk {
		return verb.AskingToWrite()
	}
	return verb
}
