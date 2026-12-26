package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"

	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
)

func TestHealthSourceRefusesBeforeItIsBound(t *testing.T) {
	var unbound healthSource
	if _, err := unbound.check(t.Context(), healthcheck.Request{}); !errors.Is(err, errHealthNotReady) {
		t.Errorf("check() error = %v, want %v", err, errHealthNotReady)
	}
	var missing *healthSource
	if _, err := missing.check(t.Context(), healthcheck.Request{}); !errors.Is(err, errHealthNotReady) {
		t.Errorf("nil check() error = %v, want %v", err, errHealthNotReady)
	}
}

func TestTheCheckedKeysTellAnOverloadedProvider(t *testing.T) {
	if checkedKeys(nil) != nil {
		t.Fatal("a daemon without a key proxy must have no keys to check")
	}
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareVendors(&contracts.Default)
	proxy := openKeyProxy(t, overloadedUpstream(t))
	read := checkedKeys(proxy)
	if before := read(time.Now()); before.Listen != proxy.Listen() || len(before.Pools) != 1 || before.Pools[0].Usable != 1 || before.Pools[0].Overloaded {
		t.Fatalf("keys = %+v, want one usable key", before)
	}
	if status := relayOneCall(t, proxy); status != overloadStatus {
		t.Fatalf("status %d, want the overload relayed", status)
	}
	after := read(time.Now()).Pools[0]
	if !after.Overloaded || after.Provider != backendfixture.Provider || after.LastStatus != overloadStatus || after.CoolingFor <= 0 {
		t.Fatalf("pool = %+v, want the provider overloaded and its key cooling", after)
	}
}

func TestTheCheckedAccountsReadTheAnswerOfTheirVendor(t *testing.T) {
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	unreadable := checkedAccounts{run: func(context.Context, string, map[string]string) ([]byte, error) {
		return []byte("error: boom\n"), nil
	}}
	if _, err := unreadable.Login(t.Context(), backendfixture.Kind, nil); err == nil {
		t.Error("an unreadable answer gave no error")
	}
	if login, err := (checkedAccounts{run: accounts.OSRunner}).Login(t.Context(), "otherkind", nil); err != nil || login != healthcheck.LoginUnknown {
		t.Errorf("login of a vendor without a status check = %v, %v, want unknown", login, err)
	}
}

func TestTheCheckedAccountsAreThoseOfTheStore(t *testing.T) {
	registerBackendKinds(t, backendfixture.Kind)
	store := accounts.Store{Root: t.TempDir()}
	if _, err := store.Create(backendfixture.Kind, "work"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	checked := checkedAccounts{store: store}
	listed, err := checked.List()
	if err != nil || len(listed) != 1 || listed[0].Vendor != backendfixture.Kind || listed[0].Name != "work" || listed[0].Dir == "" {
		t.Fatalf("List() = %+v, %v, want the work account with its folder", listed, err)
	}
	command, err := checked.SignInCommand(t.Context(), backendfixture.Kind, "work")
	if want := accounts.AddCommand(backendfixture.Kind, contracts.ProfileName("work")); err != nil || command != want {
		t.Errorf("SignInCommand() = %q, %v, want %q", command, err, want)
	}
}

func TestACheckedConnectorCountsItsInstancesAndAsksItsCommand(t *testing.T) {
	service := connectorService(t.TempDir(), nil, connectorstest.New(t, "alpha").Connector())
	checked := checkedConnector(service)
	if connected, err := checked.Connected(); err != nil || connected != 0 {
		t.Fatalf("Connected() = %d, %v, want none yet", connected, err)
	}
	if err := service.Catalog().Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if connected, err := checked.Connected(); err != nil || connected != 1 || checked.Family != "alpha" {
		t.Fatalf("Connected() of %q = %d, %v, want one", checked.Family, connected, err)
	}
	if tool, drives, err := checked.Tool(t.Context()); err != nil || !drives || tool.Version != connectorstest.Version {
		t.Errorf("Tool() = %+v, %t, %v, want the command and its version", tool, drives, err)
	}
}
