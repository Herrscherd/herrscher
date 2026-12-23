package host

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

type askPluginWrites func(path []string) bool

func asksPluginWrites(policy pluginWrites, contributed func(family string) bool, readOnly func(path []string) bool) askPluginWrites {
	return func(path []string) bool {
		return policy == pluginWritesAsk && len(path) > 0 && contributed(path[0]) && !readOnly(path)
	}
}

func pluginWriteRule() authz.Rule {
	return authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionAsks, Stewards: contracts.SessionAsks, Level: contracts.LevelWrite}
}

func withPluginWrites(verb authz.Verb, asks askPluginWrites) authz.Verb {
	if !asks(verb.Path) {
		return verb
	}
	switch {
	case !verb.Rule.Mounted:
		verb.Rule = pluginWriteRule()
	case verb.Contributed:
		verb.Rule = askingRule(verb.Rule)
	}
	return verb
}

func askingRule(rule authz.Rule) authz.Rule {
	rule.Role = askingRole(rule.Role)
	rule.Sessions = askingSessions(rule.Sessions)
	rule.Stewards = askingSessions(rule.Stewards)
	return rule
}

func askingRole(role contracts.Role) contracts.Role {
	if roleRank(role) < roleRank(contracts.RoleOperator) {
		return contracts.RoleOperator
	}
	return role
}

func roleRank(role contracts.Role) int {
	switch role {
	case contracts.RoleOwner:
		return 3
	case contracts.RoleOperator:
		return 2
	case contracts.RoleMember:
		return 1
	}
	return 0
}

func askingSessions(access contracts.SessionAccess) contracts.SessionAccess {
	if access == contracts.SessionNever {
		return access
	}
	return contracts.SessionAsks
}
