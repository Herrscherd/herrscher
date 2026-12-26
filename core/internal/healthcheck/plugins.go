package healthcheck

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/health"
)

const reportMargin = 250 * time.Millisecond

func gatewayProbes(live []string) []health.Probe {
	plugins := contracts.Default.Gateways()
	probes := make([]health.Probe, 0, len(plugins))
	for index := range plugins {
		plugin := plugins[index]
		kind := plugin.Manifest.Kind
		probes = append(probes, health.Probe{
			Check: identified(health.Check{Group: health.GroupGateways, Name: kind}, plugin.Manifest),
			Run:   gatewayRun(plugin, slices.Contains(live, kind)),
		})
	}
	return probes
}

func gatewayRun(plugin contracts.Plugin, live bool) probeRun {
	if !live {
		return reports(contracts.ProbeReport{State: contracts.HealthOff})
	}
	if plugin.Probe != nil {
		return pluginRun(plugin.Manifest.Config, plugin.Probe, "", envx.Getenv)
	}
	return reports(contracts.ProbeReport{State: contracts.HealthOK})
}

func memoryProbes(askRemote func(ctx context.Context) health.RemoteMemory) []health.Probe {
	memories := contracts.Default.Memories()
	live := servedMemory(memories)
	probes := make([]health.Probe, 0, len(memories)+1)
	for index := range memories {
		plugin := memories[index]
		kind := plugin.Manifest.Kind
		run := reports(contracts.ProbeReport{State: contracts.HealthOff})
		if askRemote == nil {
			run = memoryRun(plugin, kind == live)
		}
		probes = append(probes, health.Probe{Check: health.Check{Group: health.GroupMemory, Name: kind}, Run: run})
	}
	if askRemote != nil {
		probes = append(probes, remoteMemoryProbe(askRemote))
	}
	return probes
}

func remoteMemoryProbe(ask func(ctx context.Context) health.RemoteMemory) health.Probe {
	return health.Probe{
		Check: health.Check{Group: health.GroupMemory, Name: health.ServiceRemoteMemory},
		Run: func(ctx context.Context, _ bool) (contracts.ProbeReport, health.Measured) {
			asking, cancel := leavingTimeToReport(ctx)
			defer cancel()
			remote := ask(asking)
			return contracts.ProbeReport{State: remoteMemoryState(remote)}, health.Measured{RemoteMemory: &remote}
		},
	}
}

func remoteMemoryState(remote health.RemoteMemory) contracts.HealthState {
	switch {
	case remote.Reason == nil:
		return contracts.HealthOK
	case remote.Instance != "":
		return contracts.HealthDegraded
	default:
		return contracts.HealthDown
	}
}

func leavingTimeToReport(ctx context.Context) (context.Context, context.CancelFunc) {
	deadline, bounded := ctx.Deadline()
	if !bounded {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, deadline.Add(-reportMargin))
}

func servedMemory(memories []contracts.Plugin) string {
	for index := range memories {
		if memories[index].Memory != nil {
			return memories[index].Manifest.Kind
		}
	}
	return ""
}

func memoryRun(plugin contracts.Plugin, live bool) probeRun {
	if plugin.Probe != nil {
		return pluginRun(plugin.Manifest.Config, plugin.Probe, "", os.Getenv)
	}
	state := contracts.HealthOff
	if live {
		state = contracts.HealthOK
	}
	return reports(contracts.ProbeReport{State: state})
}

func identified(check health.Check, manifest contracts.Manifest) health.Check {
	if facts, err := declaration.ReadManifestFacts(manifest); err == nil {
		check.Maker, check.Access = facts.Maker, facts.Access
	}
	check.DisplayName = manifest.DisplayName
	check.ShortName = manifest.ShortName
	check.Logo = manifest.Logo
	check.ThreadPerAgent = manifest.Capabilities.SessionThreads
	return check
}

func pluginRun(settings []contracts.Setting, probe contracts.HealthProber, account contracts.ProfileName, getenv func(string) string) probeRun {
	return func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Measured) {
		cfg, err := contracts.Resolve(settings, getenv)
		if err != nil {
			return settingsReport(err), health.Measured{}
		}
		return probe(ctx, contracts.ProbeAccess{Getenv: getenv, Account: account, Config: cfg, Deep: deep}), health.Measured{}
	}
}

func settingsReport(err error) contracts.ProbeReport {
	missing, ok := errors.AsType[*contracts.MissingSettingsError](err)
	if !ok || len(missing.Missing) == 0 {
		return health.Unreachable(err)
	}
	name, fromEnv := missingEnvName(missing.Missing[0])
	if !fromEnv {
		return health.Unreachable(err)
	}
	return contracts.ProbeReport{
		State:  contracts.HealthDown,
		Detail: contracts.Notice{Code: contracts.CodeHealthEnvMissing, Args: []contracts.Arg{contracts.Text("Name", name)}},
		Remedy: contracts.Notice{Code: contracts.CodeHealthRemedyEnvRestart, Args: []contracts.Arg{contracts.Text("Name", name)}},
	}
}

func missingEnvName(entry string) (string, bool) {
	_, name, found := strings.Cut(entry, " (set ")
	return strings.TrimSuffix(name, ")"), found
}
