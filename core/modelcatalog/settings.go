package modelcatalog

import (
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
)

const (
	envModelsTTL      = "HERRSCHER_MODELS_TTL"
	envModelsTimeout  = "HERRSCHER_MODELS_TIMEOUT"
	envModelsDiscover = "HERRSCHER_MODELS_DISCOVER"
	envModelsHidden   = "HERRSCHER_MODELS_HIDDEN"

	defaultModelsTTL     = time.Hour
	defaultModelsTimeout = 15 * time.Second
	noneVendors          = "none"
)

type discoverySettings struct {
	ttl     time.Duration
	timeout time.Duration
	vendors map[string]bool
	policy  contracts.RoutePolicy
	logins  vendorLogins
}

func resolveDiscoverySettings() discoverySettings {
	return discoverySettings{
		ttl:     durationSetting(envModelsTTL, defaultModelsTTL),
		timeout: durationSetting(envModelsTimeout, defaultModelsTimeout),
		vendors: vendorSetting(envx.Getenv(envModelsDiscover)),
		policy:  ResolvePolicy(envx.Getenv),
	}
}

func (s discoverySettings) disabled() bool {
	return s.vendors != nil && len(s.vendors) == 0
}

func (s discoverySettings) enabled(vendor string) bool {
	return s.vendors == nil || s.vendors[vendor]
}

func durationSetting(name string, fallback time.Duration) time.Duration {
	text := strings.TrimSpace(envx.Getenv(name))
	if text == "" {
		return fallback
	}
	value, err := time.ParseDuration(text)
	if err != nil || value <= 0 {
		slog.Warn("ignoring invalid model setting", "setting", name, "value", text)
		return fallback
	}
	return value
}

func vendorSetting(raw string) map[string]bool {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "":
		return nil
	case noneVendors:
		return make(map[string]bool)
	default:
		return envx.List(raw)
	}
}
