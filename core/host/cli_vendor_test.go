package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var errTestBackendNotStarted = errors.New("test backend is not started")

func testBackendPlugin(kind string) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: kind}}},
		Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			return nil, errTestBackendNotStarted
		},
		Declaration: &contracts.BackendDeclaration{
			Home: contracts.HomeDeclaration{Env: strings.ToUpper(kind) + "_HOME", Dir: "." + kind},
		},
	}
}

func registerBackendKinds(t *testing.T, kinds ...string) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	for _, kind := range kinds {
		if kind == backendfixture.Kind {
			backendfixture.Declare(&contracts.Default)
			continue
		}
		contracts.Default.Register(testBackendPlugin(kind))
	}
}

func TestLaunchVendorResolvesTheVendorFromTheRequestThenTheCommand(t *testing.T) {
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	t.Setenv("HERRSCHER_BACKEND", "")
	cases := []struct {
		name, vendor, cmd, want string
	}{
		{name: "an explicit vendor beats the command", vendor: "otherkind", cmd: backendfixture.Kind + " --x", want: "otherkind"},
		{name: "the command names the vendor", cmd: backendfixture.Kind + " --x", want: backendfixture.Kind},
		{name: "the command behind env names the vendor", cmd: "env HERRSCHER_X=1 /opt/bin/otherkind", want: "otherkind"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := launchVendor(nil, tc.vendor, "", tc.cmd)
			if err != nil {
				t.Fatalf("launchVendor(%q, %q): %v", tc.vendor, tc.cmd, err)
			}
			if got != tc.want {
				t.Fatalf("launchVendor(%q, %q) = %q, want %q", tc.vendor, tc.cmd, got, tc.want)
			}
		})
	}
}

func TestLaunchVendorWithoutAHintNeedsADefaultBackendChosen(t *testing.T) {
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	t.Setenv("HERRSCHER_BACKEND", "")
	_, err := launchVendor(nil, "", "", "")
	if !errors.Is(err, errDefaultBackendUnset) {
		t.Fatalf("launchVendor without a hint: err = %v, want errDefaultBackendUnset", err)
	}
}

func TestLaunchVendorReadsTheEnvironmentVendorWhenNothingIsRequested(t *testing.T) {
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	cases := []struct {
		name, env, cmd, want string
	}{
		{name: "the environment vendor is used when the command names none", env: "otherkind", want: "otherkind"},
		{name: "the command beats the environment vendor", env: "otherkind", cmd: backendfixture.Kind + " --x", want: backendfixture.Kind},
		{name: "the command behind env beats the environment vendor", env: "otherkind", cmd: "env FOO=1 " + backendfixture.Kind, want: backendfixture.Kind},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HERRSCHER_BACKEND", tc.env)
			got, err := launchVendor(nil, "", "", tc.cmd)
			if err != nil {
				t.Fatalf("launchVendor: %v", err)
			}
			if got != tc.want {
				t.Fatalf("launchVendor(env=%q, cmd=%q) = %q, want %q", tc.env, tc.cmd, got, tc.want)
			}
		})
	}
}
