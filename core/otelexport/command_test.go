package otelexport

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func sampleCommand() Command {
	started := time.Unix(100, 0)
	return Command{
		Device:  "dev-1",
		Name:    "phone",
		Role:    "owner",
		Route:   "tailnet",
		Verb:    "device",
		Subverb: "list",
		Outcome: CommandAccepted,
		Started: started,
		Ended:   started.Add(40 * time.Millisecond),
	}
}

func onlySpan(t *testing.T, memory *tracetest.InMemoryExporter) map[attribute.Key]attribute.Value {
	t.Helper()
	spans := memory.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	attrs := make(map[attribute.Key]attribute.Value, len(spans[0].Attributes))
	for _, kv := range spans[0].Attributes {
		attrs[kv.Key] = kv.Value
	}
	return attrs
}

func TestExportCommandCarriesTheStableAttributes(t *testing.T) {
	exporter, memory := recordingExporter(t)
	exporter.ExportCommand(context.Background(), sampleCommand())
	attrs := onlySpan(t, memory)
	want := map[attribute.Key]string{
		"herrscher.device.id":       "dev-1",
		"herrscher.device.name":     "phone",
		"herrscher.device.role":     "owner",
		"herrscher.device.route":    "tailnet",
		"herrscher.command.verb":    "device",
		"herrscher.command.subverb": "list",
		"herrscher.command.outcome": "accepted",
	}
	for key, value := range want {
		if got := attrs[key].AsString(); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
	if span := memory.GetSpans()[0]; span.Name != "herrscher.device.command" {
		t.Errorf("span name = %q", span.Name)
	}
}

func TestExportCommandOmitsEmptyOptionalAttributes(t *testing.T) {
	exporter, memory := recordingExporter(t)
	command := sampleCommand()
	command.Name = ""
	command.Subverb = ""
	exporter.ExportCommand(context.Background(), command)
	attrs := onlySpan(t, memory)
	for _, key := range []attribute.Key{"herrscher.device.name", "herrscher.command.subverb"} {
		if _, present := attrs[key]; present {
			t.Errorf("%s present for an empty value", key)
		}
	}
}

func TestExportCommandMarksOnlyAnErroredCommandAsFailed(t *testing.T) {
	for outcome, failed := range map[CommandOutcome]bool{
		CommandAccepted:      false,
		CommandRefusedByRole: false,
		CommandRefusedHuman:  false,
		CommandErrored:       true,
	} {
		exporter, memory := recordingExporter(t)
		command := sampleCommand()
		command.Outcome = outcome
		exporter.ExportCommand(context.Background(), command)
		status := memory.GetSpans()[0].Status
		if (status.Code == codes.Error) != failed {
			t.Errorf("outcome %q: status %v, failed = %v", outcome, status.Code, failed)
		}
		if status.Description != "" {
			t.Errorf("outcome %q: status description = %q, want none", outcome, status.Description)
		}
	}
}

func TestDisabledExporterRecordsNoCommandSpan(t *testing.T) {
	memory := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(memory))
	t.Cleanup(func() {
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	exporter := Exporter{tracer: provider.Tracer(tracerName)}
	exporter.ExportCommand(context.Background(), sampleCommand())
	if spans := memory.GetSpans(); len(spans) != 0 {
		t.Fatalf("a disabled exporter recorded %d spans, want none", len(spans))
	}
}
