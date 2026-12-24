package config

import (
	"errors"
	"strings"
)

// PluginWritesKey is the config key of how a session's agent role treats the
// verbs plugins contribute that are not declared read only.
const PluginWritesKey = "approvals.pluginWrites"

// PluginWrites is how a session's agent role treats the verbs plugins contribute that are not declared read only.
type PluginWrites int

const (
	// PluginWritesAllow leaves the verb under its own rule.
	PluginWritesAllow PluginWrites = iota
	// PluginWritesAsk makes a human answer for each call.
	PluginWritesAsk
)

// ErrPluginWrites reports a treatment of the plugin writes that is none of
// allow and ask.
var ErrPluginWrites = errors.New("the accepted values are allow and ask")

// String returns the word the configuration writes for p.
func (p PluginWrites) String() string {
	if p == PluginWritesAsk {
		return "ask"
	}
	return "allow"
}

// ParsePluginWrites reads allow or ask, ignoring case and surrounding space. No text means allow, and any other text means ask, with ErrPluginWrites.
func ParsePluginWrites(text string) (PluginWrites, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", PluginWritesAllow.String():
		return PluginWritesAllow, nil
	case PluginWritesAsk.String():
		return PluginWritesAsk, nil
	}
	return PluginWritesAsk, ErrPluginWrites
}

// PluginWrites is the treatment of the plugin writes the configuration asks
// for, empty when it says none.
func (c Config) PluginWrites() string {
	if c.Approvals == nil {
		return ""
	}
	return c.Approvals.PluginWrites
}

func repairPluginWrites(cfg *Config) []IgnoredValue {
	treatment, err := ParsePluginWrites(cfg.PluginWrites())
	if err == nil {
		return nil
	}
	ignored := ignore(PluginWritesKey, cfg.PluginWrites(), err, FallbackAsk)
	cfg.Approvals.PluginWrites = treatment.String()
	return []IgnoredValue{ignored}
}
