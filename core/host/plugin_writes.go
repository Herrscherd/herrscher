package host

import (
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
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
}

func resolvePluginWrites(getenv func(string) string, configured config.Config) pluginWritesSetting {
	raw := strings.TrimSpace(getenv(EnvPluginWrites))
	if raw == "" {
		raw = strings.TrimSpace(configured.PluginWrites())
	}
	switch strings.ToLower(raw) {
	case "", pluginWritesAllowName:
		return pluginWritesSetting{policy: pluginWritesAllow}
	case pluginWritesAskName:
		return pluginWritesSetting{policy: pluginWritesAsk}
	}
	return pluginWritesSetting{policy: pluginWritesAsk, unknown: raw}
}

func (h *hub) contributedClass(path []string, contributed bool) authz.ConnectorClass {
	if class := h.connectors.class(path); class != authz.NotConnector {
		return class
	}
	return contributedWriteClass(h.pluginWrites, contributed, h.reg != nil && h.reg.ReadOnly(path))
}

func contributedWriteClass(policy pluginWrites, contributed, declaredRead bool) authz.ConnectorClass {
	if contributed && !declaredRead && policy == pluginWritesAsk {
		return authz.ConnectorAsk
	}
	return authz.NotConnector
}
