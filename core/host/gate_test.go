package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func gateRegistry(t *testing.T) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind: "banyan", Category: contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool},
		},
	})
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind: "cypress", Category: contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{
				Gate:    contracts.GrainNone,
				GateWhy: "agent exposes no permission hook",
			},
		},
	})
}

func TestABackendIsGatedOnlyWhenItsManifestShowsEveryCall(t *testing.T) {
	gateRegistry(t)
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: "acacia", Category: contracts.CategoryBackend}})

	if why := ungatedBackend("banyan"); why != nil {
		t.Fatalf("banyan shows every call, got %v", why)
	}
	if why := ungatedBackend("cypress"); why == nil || why.Error() != "agent exposes no permission hook" {
		t.Fatalf("cypress must give the reason of its manifest, got %v", why)
	}
	if why := ungatedBackend("acacia"); !errors.Is(why, approval.ErrNoChannel) {
		t.Fatalf("a manifest without a reason = %v, want ErrNoChannel", why)
	}
}

func TestABackendNothingHereNamesIsUngatedWithItsReason(t *testing.T) {
	gateRegistry(t)

	if why := ungatedBackend(""); !errors.Is(why, approval.ErrBackendUnnamed) {
		t.Fatalf("no vendor = %v, want ErrBackendUnnamed", why)
	}
	if unknown, found := errors.AsType[*approval.UnknownBackendError](ungatedBackend("ginkgo")); !found || unknown.Vendor != "ginkgo" {
		t.Fatalf("an unknown vendor = %v, want UnknownBackendError", ungatedBackend("ginkgo"))
	}
}
