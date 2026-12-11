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

func TestDefaultCommandIsTheConfiguredOneThenThePreferredOneThenTheFirstInstalled(t *testing.T) {
	backend := func(kind string, settings ...contracts.Setting) contracts.Plugin {
		return contracts.Plugin{
			Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend, Config: settings},
			Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
				return nil, errNoBackendPlugin
			},
		}
	}
	installed := []contracts.Plugin{
		backend("without-command"),
		backend("first", contracts.Setting{Key: settingCmd, Default: "first-cli"}),
		backend("second", contracts.Setting{Key: settingCmd, Default: "second-cli"}),
	}
	for _, tc := range []struct {
		configured, preferred, want string
	}{
		{configured: "own --flag", preferred: "second", want: "own --flag"},
		{preferred: "second", want: "second-cli"},
		{preferred: "without-command", want: "first-cli"},
		{want: "first-cli"},
	} {
		got, err := DefaultCommand(tc.configured, tc.preferred, installed)
		if err != nil || got != tc.want {
			t.Errorf("DefaultCommand(%q, %q) = %q, %v; want %q", tc.configured, tc.preferred, got, err, tc.want)
		}
	}
	for idx, order := range map[int]int{1: 2, 2: 1} {
		installed[idx].Declaration = &contracts.BackendDeclaration{Usage: contracts.UsageDeclaration{Name: "shown", Order: order}}
	}
	if got, err := DefaultCommand("", "", installed); err != nil || got != "second-cli" {
		t.Errorf("DefaultCommand with declared places = %q, %v; want the backend shown first", got, err)
	}
	installed[2].Declaration.Usage.Name = ""
	if got, err := DefaultCommand("", "", installed); err != nil || got != "first-cli" {
		t.Errorf("DefaultCommand with one backend out of the panels = %q, %v; want the one shown", got, err)
	}
	if got, err := DefaultCommand("", "", installed[:1]); !errors.Is(err, errNoBackendPlugin) {
		t.Fatalf("DefaultCommand without a backend = %q, %v; want errNoBackendPlugin", got, err)
	}
}
