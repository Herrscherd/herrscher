package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAUnlinkedDeviceReachesTheContractLayerWithItsOwnIdentity(t *testing.T) {
	ctx := withIdentityPrincipal(context.Background(), authz.DevicePrincipal("phone"))
	if got := contracts.PrincipalFrom(ctx); got != authz.DevicePrefix+"phone" {
		t.Fatalf("the device reaches the manager as %q, want %q", got, authz.DevicePrefix+"phone")
	}
}

func TestAUnlinkedDeviceReachesTheSessionVerbAsItself(t *testing.T) {
	var seen string
	h := hubRunning(t, []string{"session", "create"}, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		seen = contracts.PrincipalFrom(ctx)
		return contracts.Result{}, nil
	})
	if _, err := h.st.SetRole(authz.DevicePrefix+"phone", "owner", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Create(withIdentityPrincipal(context.Background(), authz.DevicePrincipal("phone")), contracts.CreateSession{Name: "lead"}); err != nil {
		t.Fatal(err)
	}
	if seen != authz.DevicePrefix+"phone" {
		t.Fatalf("the session verb ran as %q, want %q", seen, authz.DevicePrefix+"phone")
	}
}
