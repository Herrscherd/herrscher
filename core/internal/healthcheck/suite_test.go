package healthcheck

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	testForgeKind = "forge-one"
	testOrigin    = "https://forge.example.test/octo/herrscher"
)

type stubAccounts struct {
	listed    []Account
	login     Login
	loginErr  error
	command   string
	signInErr error
}

func (a stubAccounts) List() ([]Account, error) {
	return a.listed, nil
}

func (a stubAccounts) Login(context.Context, string, map[string]string) (Login, error) {
	return a.login, a.loginErr
}

func (a stubAccounts) SignInCommand(_ context.Context, _ string, account contracts.ProfileName) (string, error) {
	return a.command + string(account), a.signInErr
}

func suiteWith(t *testing.T, change func(*Needs)) *Suite {
	t.Helper()
	needs := Needs{
		Now:          time.Now,
		Accounts:     stubAccounts{},
		Models:       func(_ string, access contracts.ProbeAccess) contracts.ProbeAccess { return access },
		SelfTools:    func() health.SelfTools { return health.SelfTools{} },
		AskSelfTools: func(context.Context) (int, error) { return 0, nil },
		Interfaces:   func() []RejectedInterface { return nil },
		RTK:          func() health.RTK { return health.RTK{} },
		Compactions:  func() CompactionHistory { return CompactionHistory{} },
	}
	change(&needs)
	return New(needs)
}

func registerOnly(t *testing.T, plugins ...plugin.Plugin) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for index := range plugins {
		plugin.Default.Register(plugins[index])
	}
}

func checkNamed(t *testing.T, snapshot health.Snapshot, group health.Group, name string) health.Check {
	t.Helper()
	index := slices.IndexFunc(snapshot.Checks, func(check health.Check) bool { return check.Group == group && check.Name == name })
	if index < 0 {
		t.Fatalf("checks = %+v, want %s in group %v", snapshot.Checks, name, group)
	}
	return snapshot.Checks[index]
}

func TestASnapshotTellsTheDaemonAndItsCompactionStack(t *testing.T) {
	now := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	registerOnly(t)
	stack := []string{"oak", "elm"}
	suite := suiteWith(t, func(needs *Needs) {
		needs.Now = func() time.Time { return now }
		needs.Daemon = health.Daemon{PID: 42, Socket: "/run/herrscher.sock"}
		needs.Compactors = stack
	})
	snapshot := suite.Run(t.Context(), Request{})
	if snapshot.Daemon.PID != 42 || !snapshot.ProbedAt.Equal(now) || !slices.Equal(snapshot.CompactStack, stack) {
		t.Fatalf("snapshot = %+v, want the daemon, the time and the stack", snapshot)
	}
	checkNamed(t, snapshot, health.GroupCore, health.ServiceDaemon)
	checkNamed(t, snapshot, health.GroupCompaction, "elm")
}

func TestASnapshotWithoutAKeyProxyHasNoProxyCheck(t *testing.T) {
	registerOnly(t)
	for _, check := range suiteWith(t, func(*Needs) {}).Run(t.Context(), Request{}).Checks {
		if check.Name == health.ServiceProxy || check.Group == health.GroupKeys {
			t.Errorf("check = %+v, want none without a key proxy", check)
		}
	}
}

func TestASnapshotTellsThePoolOfEachProvider(t *testing.T) {
	registerOnly(t)
	now := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	var asked time.Time
	suite := suiteWith(t, func(needs *Needs) {
		needs.Now = func() time.Time { return now }
		needs.Keys = func(at time.Time) KeyProxy {
			asked = at
			return KeyProxy{Listen: ":8787", Pools: []KeyPool{
				{Provider: "acacia", Pool: health.Pool{Keys: 2, Usable: 2}},
				{Provider: "birch", Pool: health.Pool{Keys: 3, Usable: 1}},
			}}
		}
	})
	snapshot := suite.Run(t.Context(), Request{})
	if !asked.Equal(now) {
		t.Errorf("pools read at %v, want %v", asked, now)
	}
	if proxy := checkNamed(t, snapshot, health.GroupCore, health.ServiceProxy); proxy.Facts.Providers != 2 || proxy.Facts.Listen != ":8787" {
		t.Errorf("proxy facts = %+v, want two providers on :8787", proxy.Facts)
	}
	for name, usable := range map[string]int{"acacia": 2, "birch": 1} {
		if pool := checkNamed(t, snapshot, health.GroupKeys, name).Facts.Pool; pool == nil || pool.Usable != usable {
			t.Errorf("pool of %s = %+v, want %d usable keys", name, pool, usable)
		}
	}
}

func TestADeepRequestTellsTheToolsTheServerAnswered(t *testing.T) {
	registerOnly(t)
	suite := suiteWith(t, func(needs *Needs) {
		needs.SelfTools = func() health.SelfTools { return health.SelfTools{Enabled: true, Tools: 3} }
		needs.AskSelfTools = func(context.Context) (int, error) { return 17, nil }
	})
	for _, tt := range []struct {
		name   string
		caller authz.Principal
		deep   bool
		want   int
	}{
		{name: "shallow", want: 3},
		{name: "deep", deep: true, want: 17},
		{name: "deep from a session", caller: authz.Principal{Session: "s1"}, deep: true, want: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			check := checkNamed(t, suite.Run(authz.WithPrincipal(t.Context(), tt.caller), Request{Deep: tt.deep}), health.GroupCore, health.ServiceSelfTools)
			if check.Facts.SelfTools == nil || check.Facts.SelfTools.Tools != tt.want {
				t.Fatalf("self tools = %+v, want %d tools", check.Facts.SelfTools, tt.want)
			}
		})
	}
}

func TestSelfToolsAreDegradedWhenTheyDoNotAnswerOrMissAnEntry(t *testing.T) {
	refusing := func(context.Context) (int, error) { return 0, errors.New("no answer") }
	report, _ := selfToolsProbe(health.SelfTools{Enabled: true}, refusing).Run(t.Context(), true)
	if report.State != contracts.HealthDegraded || report.Detail.Code != contracts.CodeUnexpected {
		t.Errorf("report = %+v, want degraded with the reason", report)
	}
	report, _ = selfToolsProbe(health.SelfTools{Enabled: true, Missing: []string{"s1: .mcp.json"}}, refusing).Run(t.Context(), false)
	if report.State != contracts.HealthDegraded {
		t.Errorf("state = %v, want degraded while an entry is missing", report.State)
	}
}

func TestIgnoredConfigValuesMakeADegradedCheck(t *testing.T) {
	ignored := []health.ConfigValue{{Key: "compactAt", Value: "150"}}
	probes := configProbes(ignored)
	if len(probes) != 1 || probes[0].Check.Name != health.ServiceConfig || !slices.Equal(probes[0].Check.Facts.ConfigIgnored, ignored) {
		t.Fatalf("probes = %+v, want one config check listing the value", probes)
	}
	if report, _ := probes[0].Run(t.Context(), false); report.State != contracts.HealthDegraded {
		t.Errorf("state = %v, want degraded", report.State)
	}
	if configProbes(nil) != nil {
		t.Error("a config without ignored values must add no check")
	}
}

func TestARejectedInterfaceIsDegradedWithItsReason(t *testing.T) {
	registerOnly(t)
	suite := suiteWith(t, func(needs *Needs) {
		needs.Interfaces = func() []RejectedInterface {
			return []RejectedInterface{{Kind: "album", Code: contracts.CodeHealthInterfaceVerb}}
		}
	})
	check := checkNamed(t, suite.Run(t.Context(), Request{}), health.GroupInterfaces, "album")
	if check.Report.State != contracts.HealthDegraded || check.Report.Detail.Code != contracts.CodeHealthInterfaceVerb {
		t.Fatalf("report = %+v, want degraded with the reason", check.Report)
	}
}

func watchingSuite(t *testing.T, clock *manualClock, codeForge forge.Forge, creds forge.Credentials, opening func(forge.Credentials)) *Suite {
	t.Helper()
	registerOnly(t, plugin.Plugin{
		Manifest: contracts.Manifest{Kind: testForgeKind, Category: contracts.CategoryForge},
		Forge: func(_ context.Context, _ contracts.PluginConfig, _ contracts.ForgeHost, given forge.Credentials) (forge.Forge, error) {
			opening(given)
			return codeForge, nil
		},
	})
	return suiteWith(t, func(needs *Needs) {
		needs.Now = clock.Now
		needs.Forges = []Forge{{Name: "octo", Host: testForgeHost(), Credentials: creds}}
	})
}

func TestAWatchingClientReusesTheForgeAnswerFromOneRequestToTheNext(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)}
	codeForge := connectedAs(4000)
	suite := watchingSuite(t, clock, codeForge, stubConnectionCredentials{}, func(forge.Credentials) {})
	for range 3 {
		check := checkNamed(t, suite.Run(t.Context(), Request{Watching: true, Origin: testOrigin}), health.GroupForge, "octo")
		if check.Facts.Forge == nil || check.Facts.Forge.Repo != "octo/herrscher" {
			t.Fatalf("forge facts = %+v, want the checkout", check.Facts.Forge)
		}
		clock.now = clock.now.Add(15 * time.Second)
	}
	if codeForge.connects != 1 {
		t.Fatalf("three watched requests asked the forge %d times, want once", codeForge.connects)
	}
	suite.Run(t.Context(), Request{Origin: testOrigin})
	if codeForge.connects != 2 {
		t.Errorf("a plain request left the forge asked %d times, want it asked again", codeForge.connects)
	}
}

func TestForgeCredentialsReachTheForge(t *testing.T) {
	var opened forge.Credentials
	creds := stubConnectionCredentials{}
	watchingSuite(t, &manualClock{now: time.Now()}, connectedAs(4000), creds, func(given forge.Credentials) { opened = given }).Run(t.Context(), Request{})
	if opened != creds {
		t.Errorf("forge opened with %v, want the connection's own credentials", opened)
	}
}

func TestNoForgeCheckWithoutAConnectionOrAForge(t *testing.T) {
	registerOnly(t)
	forges := watchedForges([]Forge{{Name: "octo", Host: testForgeHost()}}, time.Now)
	if probes := forgeProbes(forges, Request{}); len(probes) != 0 {
		t.Errorf("probes without a forge plugin = %d, want none", len(probes))
	}
	if probes := forgeProbes(nil, Request{}); len(probes) != 0 {
		t.Errorf("probes without connections = %d, want none", len(probes))
	}
}
