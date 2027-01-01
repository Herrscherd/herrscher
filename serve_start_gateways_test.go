package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gateways"
)

func noGatewayBuild(ctx context.Context) (*gateways.Hub, error) {
	return gateways.Build(ctx, nil, func(string) string { return "" })
}

func runStartGateways(t *testing.T, build func(context.Context) (*gateways.Hub, error)) string {
	t.Helper()
	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeQuietly(stderr) })
	if started := startGatewaysWith(context.Background(), testMessages(), testLang(), stderr, build); len(started.gws) != 0 {
		t.Fatalf("gateways = %v, want none", started.gws)
	}
	data, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStartGatewaysSaysNoGatewayIsSetUp(t *testing.T) {
	_, buildErr := noGatewayBuild(context.Background())
	want := gatewayUnavailableLine(testMessages(), testLang(), buildErr) + "\n"

	got := runStartGateways(t, noGatewayBuild)
	if got != want {
		t.Fatalf("stderr = %q, want the gateway_none line %q", got, want)
	}
	if !strings.Contains(got, "no chat gateway is set up") {
		t.Fatalf("expected the no-gateway wording, got %q", got)
	}
}

func TestStartGatewaysReportsRealBuildFailure(t *testing.T) {
	const boom = "gateway boom"
	failing := func(context.Context) (*gateways.Hub, error) { return nil, errors.New(boom) }
	want := gatewayUnavailableLine(testMessages(), testLang(), errors.New(boom)) + "\n"

	got := runStartGateways(t, failing)
	if got != want {
		t.Fatalf("stderr = %q, want the gateway_unavailable line %q", got, want)
	}
	if !strings.Contains(got, boom) {
		t.Fatalf("unavailable line should carry the error text, got %q", got)
	}
	if strings.Contains(got, "no chat gateway is set up") {
		t.Fatalf("a real failure must not read as no gateway, got %q", got)
	}
}
