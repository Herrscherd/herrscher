package clitext

// Keys of the fallbacks of an unreadable configuration.
const (
	WarnConfigFallbackAsk   = "cli.warn.config_fallback_ask"
	WarnConfigFallbackOff   = "cli.warn.config_fallback_off"
	WarnConfigFallbackUnset = "cli.warn.config_fallback_unset"
)

func configKeys() map[Key][]string {
	return map[Key][]string{
		WarnConfigFallbackAsk:   nil,
		WarnConfigFallbackOff:   nil,
		WarnConfigFallbackUnset: nil,
	}
}
