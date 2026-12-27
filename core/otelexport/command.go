package otelexport

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Command is one remote command a device ran, as the host saw it. Only the fields below leave the process: the arguments of the command never do, and Verb and Subverb are the names the command registry resolved. Outcome is the string a collector sees, and Failed marks the span as an error.
type Command struct {
	Device  string
	Name    string
	Role    string
	Route   string
	Verb    string
	Subverb string
	Outcome string
	Failed  bool
	Started time.Time
	Ended   time.Time
}

const (
	commandSpanName    = "herrscher.device.command"
	commandDeviceID    = attribute.Key("herrscher.device.id")
	commandDeviceName  = attribute.Key("herrscher.device.name")
	commandDeviceRole  = attribute.Key("herrscher.device.role")
	commandDeviceRoute = attribute.Key("herrscher.device.route")
	commandVerb        = attribute.Key("herrscher.command.verb")
	commandSubverb     = attribute.Key("herrscher.command.subverb")
	commandOutcome     = attribute.Key("herrscher.command.outcome")
)

// ExportCommand sends one device command as a span. It only queues the span, so it never waits for the collector. A disabled exporter does nothing.
func (e Exporter) ExportCommand(ctx context.Context, command Command) {
	if !e.Enabled() {
		return
	}
	_, span := e.tracer.Start(ctx, commandSpanName, trace.WithSpanKind(trace.SpanKindServer), trace.WithTimestamp(command.Started), trace.WithAttributes(commandAttributes(command)...))
	if command.Failed {
		span.SetStatus(codes.Error, "")
	}
	span.End(trace.WithTimestamp(command.Ended))
}

func commandAttributes(command Command) []attribute.KeyValue {
	attrs := appendText(nil, commandDeviceID, command.Device)
	attrs = appendText(attrs, commandDeviceName, command.Name)
	attrs = appendText(attrs, commandDeviceRole, command.Role)
	attrs = appendText(attrs, commandDeviceRoute, command.Route)
	attrs = appendText(attrs, commandVerb, command.Verb)
	attrs = appendText(attrs, commandSubverb, command.Subverb)
	return appendText(attrs, commandOutcome, command.Outcome)
}
