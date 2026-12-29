package healthcheck

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/health"
)

func TestPoolStateFollowsTheUsableKeys(t *testing.T) {
	tests := []struct {
		name string
		pool KeyPool
		want contracts.HealthState
	}{
		{name: "no key configured", pool: KeyPool{}, want: contracts.HealthOff},
		{name: "every key usable", pool: KeyPool{Pool: health.Pool{Keys: 2, Usable: 2}}, want: contracts.HealthOK},
		{name: "some keys cooling", pool: KeyPool{Pool: health.Pool{Keys: 3, Usable: 1}}, want: contracts.HealthDegraded},
		{name: "no key usable after a quota status", pool: KeyPool{Pool: health.Pool{Keys: 2}}, want: contracts.HealthDegraded},
		{name: "no key usable on an overload", pool: KeyPool{Pool: health.Pool{Keys: 2}, Overloaded: true}, want: contracts.HealthDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pool.state(); got != tt.want {
				t.Errorf("state() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDaemonProbeIsOKWithItsSocket(t *testing.T) {
	probe := daemonProbe(health.Daemon{PID: 42, Socket: "/run/herrscher.sock"})
	if probe.Check.Group != health.GroupCore {
		t.Errorf("group = %v, want %v", probe.Check.Group, health.GroupCore)
	}
	if probe.Check.Facts.Socket != "/run/herrscher.sock" {
		t.Errorf("socket = %q, want %q", probe.Check.Facts.Socket, "/run/herrscher.sock")
	}
	if got, _ := probe.Run(context.Background(), false); got.State != contracts.HealthOK {
		t.Errorf("state = %v, want %v", got.State, contracts.HealthOK)
	}
}

func TestGatewayRunReportsLiveOrOff(t *testing.T) {
	tests := []struct {
		name string
		live bool
		want contracts.HealthState
	}{
		{name: "running instance", live: true, want: contracts.HealthOK},
		{name: "no instance", live: false, want: contracts.HealthOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := gatewayRun(plugin.Plugin{}, tt.live)
			if got, _ := run(context.Background(), false); got.State != tt.want {
				t.Errorf("state = %v, want %v", got.State, tt.want)
			}
		})
	}
}

func TestGatewayRunDelegatesToThePluginProbe(t *testing.T) {
	var got contracts.ProbeAccess
	declared := plugin.Plugin{Probe: func(_ context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
		got = access
		return contracts.ProbeReport{State: contracts.HealthDegraded}
	}}
	run := gatewayRun(declared, true)
	report, _ := run(context.Background(), true)
	if report.State != contracts.HealthDegraded {
		t.Errorf("state = %v, want %v", report.State, contracts.HealthDegraded)
	}
	if !got.Deep {
		t.Errorf("access.Deep = false, want true")
	}
}

func TestMemoryRunReportsLiveOrOff(t *testing.T) {
	tests := []struct {
		name string
		live bool
		want contracts.HealthState
	}{
		{name: "instantiated memory", live: true, want: contracts.HealthOK},
		{name: "memory not instantiated", live: false, want: contracts.HealthOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := memoryRun(plugin.Plugin{}, tt.live)
			if got, _ := run(context.Background(), false); got.State != tt.want {
				t.Errorf("state = %v, want %v", got.State, tt.want)
			}
		})
	}
}

func TestMemoryRunDelegatesToThePluginProbe(t *testing.T) {
	declared := plugin.Plugin{Probe: func(context.Context, contracts.ProbeAccess) contracts.ProbeReport {
		return contracts.ProbeReport{State: contracts.HealthDown}
	}}
	run := memoryRun(declared, false)
	if got, _ := run(context.Background(), false); got.State != contracts.HealthDown {
		t.Errorf("state = %v, want %v", got.State, contracts.HealthDown)
	}
}

func TestBackendRunHandsTheProfileEnvToThePluginProbe(t *testing.T) {
	const name = "HEALTH_TEST_PROFILE_HOME"
	t.Setenv(name, "from the host")
	env := map[string]string{name: "from the profile"}
	var got contracts.ProbeAccess
	declared := plugin.Plugin{Probe: func(_ context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
		got = access
		return contracts.ProbeReport{State: contracts.HealthOK}
	}}
	run := suiteWith(t, func(*Needs) {}).backendRun(declared, "work", false, env)
	if report, _ := run(context.Background(), false); report.State != contracts.HealthOK {
		t.Errorf("state = %v, want %v", report.State, contracts.HealthOK)
	}
	if got.Account != "work" {
		t.Errorf("access.Account = %q, want %q", got.Account, "work")
	}
	if value := got.Getenv(name); value != "from the profile" {
		t.Errorf("Getenv(%s) = %q, want %q", name, value, "from the profile")
	}
	if value := got.Getenv("HEALTH_TEST_UNSET_VARIABLE"); value != "" {
		t.Errorf("Getenv(unset) = %q, want empty", value)
	}
}

func TestCompactionRunIsOKWithoutAPlugin(t *testing.T) {
	run := compactionRun("herrscher-missing-compactor")
	if got, _ := run(context.Background(), false); got.State != contracts.HealthOK {
		t.Errorf("state = %v, want %v", got.State, contracts.HealthOK)
	}
}

func TestPluginProbeReceivesItsResolvedConfig(t *testing.T) {
	settings := []contracts.Setting{{Key: "token", Env: "HERRSCHER_TEST_TOKEN", Required: true}}
	getenv := func(name string) string {
		if name == "HERRSCHER_TEST_TOKEN" {
			return "secret"
		}
		return ""
	}
	var got string
	probe := func(_ context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
		got = access.Config.Get("token")
		return contracts.ProbeReport{State: contracts.HealthOK}
	}
	report, _ := pluginRun(settings, probe, "", getenv)(context.Background(), false)
	if got != "secret" || report.State != contracts.HealthOK {
		t.Fatalf("config token = %q, state = %v, want the resolved secret and ok", got, report.State)
	}
}

func TestPluginProbeIsDownWhenARequiredSettingIsMissing(t *testing.T) {
	settings := []contracts.Setting{{Key: "token", Env: "HERRSCHER_TEST_TOKEN", Required: true}}
	called := false
	probe := func(context.Context, contracts.ProbeAccess) contracts.ProbeReport {
		called = true
		return contracts.ProbeReport{State: contracts.HealthOK}
	}
	report, _ := pluginRun(settings, probe, "", func(string) string { return "" })(context.Background(), false)
	if called {
		t.Fatal("the probe ran although a required setting is missing")
	}
	if report.State != contracts.HealthDown || report.Detail.Code != contracts.CodeHealthEnvMissing {
		t.Fatalf("report = %+v, want down with the env missing detail", report)
	}
	if report.Detail.Args[0].Value() != "HERRSCHER_TEST_TOKEN" || report.Remedy.Code != contracts.CodeHealthRemedyEnvRestart {
		t.Fatalf("report = %+v, want the env variable name and an env restart remedy", report)
	}
}

func TestProfileEnvWithoutAHomeIsOff(t *testing.T) {
	if got := profileFailure(backend.ErrNoProfileHome); got.State != contracts.HealthOff {
		t.Fatalf("state = %v, want off", got.State)
	}
}

func TestProfileEnvFailureIsDownWithoutTheEnvValue(t *testing.T) {
	got := profileFailure(errors.New("profile dir unreadable"))
	if got.State != contracts.HealthDown || got.Detail.Code != contracts.CodeHealthUnreachable {
		t.Fatalf("report = %+v, want down and unreachable", got)
	}
}

func TestGatewayRunOffWhenNotLiveSkipsItsProbe(t *testing.T) {
	called := false
	probe := func(context.Context, contracts.ProbeAccess) contracts.ProbeReport {
		called = true
		return contracts.ProbeReport{State: contracts.HealthOK}
	}
	declared := plugin.Plugin{Probe: probe}
	if got, _ := gatewayRun(declared, false)(context.Background(), false); got.State != contracts.HealthOff || called {
		t.Fatalf("report = %+v, probe called = %v, want off without the probe", got, called)
	}
}

func TestProxyProbeIsOffWithoutProviders(t *testing.T) {
	if got, _ := proxyProbe(":8787", 0).Run(context.Background(), false); got.State != contracts.HealthOff {
		t.Fatalf("state = %v, want off without providers", got.State)
	}
	if got, _ := proxyProbe(":8787", 2).Run(context.Background(), false); got.State != contracts.HealthOK {
		t.Fatalf("state = %v, want ok with providers", got.State)
	}
}

func TestGatewayProbeSeesTheTokenHiddenFromTheEnvironment(t *testing.T) {
	t.Setenv("HERRSCHER_TEST_GATEWAY_TOKEN", "hidden-value")
	restore := envx.Hide([]string{"HERRSCHER_TEST_GATEWAY_TOKEN"})
	t.Cleanup(restore)
	var got string
	declared := plugin.Plugin{
		Manifest: contracts.Manifest{Config: []contracts.Setting{{Key: "token", Env: "HERRSCHER_TEST_GATEWAY_TOKEN", Required: true}}},
		Probe: func(_ context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
			got = access.Config.Get("token")
			return contracts.ProbeReport{State: contracts.HealthOK}
		},
	}
	report, _ := gatewayRun(declared, true)(context.Background(), false)
	if report.State != contracts.HealthOK || got != "hidden-value" {
		t.Fatalf("state = %v, token seen = %q, want ok with the hidden token", report.State, got)
	}
}
