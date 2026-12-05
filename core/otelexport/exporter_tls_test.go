package otelexport

import (
	"context"
	"crypto/tls"
	"testing"
	"time"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestTheHTTPExporterRefusesACollectorThatSpeaksTLS12Only(t *testing.T) {
	options, err := httpOptions(otlpTarget{raw: tlspolicytest.LegacyServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}).URL})
	if err != nil {
		t.Fatal(err)
	}
	client := otlptracehttp.NewClient(append(options, otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}))...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if stopErr := client.Stop(context.Background()); stopErr != nil {
			t.Errorf("stop exporter: %v", stopErr)
		}
	})
	tlspolicytest.RequireProtocolRefusal(t, client.UploadTraces(ctx, nil))
}

func TestTheGRPCExporterRefusesACollectorThatSpeaksTLS12Only(t *testing.T) {
	options := append(grpcOptions(otlpTarget{raw: tlspolicytest.LegacyServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}).URL}), otlptracegrpc.WithRetry(otlptracegrpc.RetryConfig{Enabled: false}))
	client := otlptracegrpc.NewClient(options...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if stopErr := client.Stop(context.Background()); stopErr != nil {
			t.Errorf("stop exporter: %v", stopErr)
		}
	})
	tlspolicytest.RequireProtocolRefusal(t, client.UploadTraces(ctx, nil))
}
