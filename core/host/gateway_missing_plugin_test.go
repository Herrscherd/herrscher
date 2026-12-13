package host

import (
	"context"
	"errors"
	"testing"
)

func TestIsNoGatewayRecognisesMissingGatewayPlugin(t *testing.T) {
	_, err := BuildHub(context.Background(), nil, func(string) string { return "" })
	if !errors.Is(err, errNoGatewayPlugin) {
		t.Fatalf("no gateway plugin should give errNoGatewayPlugin, got %v", err)
	}
	if !IsNoGateway(err) {
		t.Fatalf("IsNoGateway should recognise errNoGatewayPlugin, got false for %v", err)
	}
}
