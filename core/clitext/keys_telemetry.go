package clitext

// Keys of the telemetry failures.
const (
	TelemetryDisabledByConfig    = "cli.telemetry.disabled_by_config"
	TelemetryEndpointInvalid     = "cli.telemetry.endpoint_invalid"
	TelemetryExporterFailed      = "cli.telemetry.exporter_failed"
	TelemetryProtocolUnsupported = "cli.telemetry.protocol_unsupported"
)

func telemetryKeys() map[Key][]string {
	return map[Key][]string{
		TelemetryDisabledByConfig:    nil,
		TelemetryEndpointInvalid:     nil,
		TelemetryExporterFailed:      nil,
		TelemetryProtocolUnsupported: nil,
	}
}
