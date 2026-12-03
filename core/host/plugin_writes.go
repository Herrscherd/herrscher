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

type pluginWrites int

const (
	pluginWritesAllow pluginWrites = iota
	pluginWritesAsk
)

const (
	pluginWritesAllowName = "allow"
	pluginWritesAskName   = "ask"
)

func (p pluginWrites) String() string {
	if p == pluginWritesAsk {
		return pluginWritesAskName
	}
	return pluginWritesAllowName
}

type pluginWritesSetting struct {
	policy  pluginWrites
	unknown string
	from    string
}

func resolvePluginWrites(getenv func(string) string, configured config.Config) pluginWritesSetting {
	raw, from := strings.TrimSpace(getenv(EnvPluginWrites)), EnvPluginWrites
	if raw == "" {
		raw, from = strings.TrimSpace(configured.PluginWrites()), config.PluginWritesKey
	}
	switch strings.ToLower(raw) {
	case "", pluginWritesAllowName:
		return pluginWritesSetting{policy: pluginWritesAllow}
	case pluginWritesAskName:
		return pluginWritesSetting{policy: pluginWritesAsk}
	}
	return pluginWritesSetting{policy: pluginWritesAsk, unknown: raw, from: from}
}

func (s pluginWritesSetting) healthFacts(facts health.SelfTools) health.SelfTools {
	facts.PluginWrites, facts.PluginWritesUnknown, facts.PluginWritesFrom = s.policy.String(), s.unknown, s.from
	return facts
}

func verbClasses(connectors *connectorHost, policy pluginWrites, contributed func(family string) bool, readOnly func(path []string) bool) func(path []string) authz.ConnectorClass {
	return func(path []string) authz.ConnectorClass {
		if class := connectors.class(path); class != authz.NotConnector {
			return class
		}
		if policy == pluginWritesAsk && len(path) > 0 && contributed(path[0]) && !readOnly(path) {
			return authz.ConnectorAsk
		}
		return authz.NotConnector
	}
}

func (h *hub) verbClass(path []string) authz.ConnectorClass {
	readOnly := func(path []string) bool { return h.reg != nil && h.reg.ReadOnly(path) }
	return verbClasses(h.connectors, h.pluginWrites, func(family string) bool { return h.contributedKinds[family] }, readOnly)(path)
}
