package gateways

import (
	"context"
	"errors"
	"testing"
)

func TestIsNoGatewayRecognisesMissingGatewayPlugin(t *testing.T) {
	_, err := Build(context.Background(), nil, func(string) string { return "" })
	if !errors.Is(err, errNoPlugin) {
		t.Fatalf("no gateway plugin should give errNoPlugin, got %v", err)
	}
	if !IsNone(err) {
		t.Fatalf("IsNone should recognise errNoPlugin, got false for %v", err)
	}
}
