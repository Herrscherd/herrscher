// Package pluginwrites is how a session's agent role treats the verbs plugins contribute that write.
package pluginwrites

import (
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// EnvVar names the variable that says how a session's agent role
// treats the verbs plugins contribute that are not declared read only: allow
// or ask. It wins over approvals.pluginWrites in config.json.
const EnvVar = "HERRSCHER_PLUGIN_WRITES"

// Setting is the policy in force, with the value that was not understood and where it was read.
type Setting struct {
	Policy  config.PluginWrites
	Unknown string
	From    string
}

// Resolve reads the policy from the environment, else from config.json.
func Resolve(getenv func(string) string, configured config.Config) Setting {
	raw, from := strings.TrimSpace(getenv(EnvVar)), EnvVar
	if raw == "" {
		raw, from = strings.TrimSpace(configured.PluginWrites()), config.PluginWritesKey
	}
	policy, err := config.ParsePluginWrites(raw)
	if err != nil {
		return Setting{Policy: policy, Unknown: raw, From: from}
	}
	return Setting{Policy: policy}
}

// Apply returns verb as policy has a session run it.
func Apply(verb authz.Verb, policy config.PluginWrites) authz.Verb {
	if policy == config.PluginWritesAsk {
		return verb.AskingToWrite()
	}
	return verb
}
