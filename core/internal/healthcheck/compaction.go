package healthcheck

import (
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/health"
)

func compactionProbes(names []string, history CompactionHistory, keyOf func(string) *health.CompactionKey) []health.Probe {
	probes := make([]health.Probe, 0, len(names))
	for _, name := range names {
		facts := history.facts(name)
		facts.CompactionKey = keyOf(name)
		probes = append(probes, health.Probe{
			Check: health.Check{Group: health.GroupCompaction, Name: name, Facts: facts},
			Run:   compactionRun(name),
		})
	}
	return probes
}

func (h CompactionHistory) facts(name string) health.Facts {
	last := latest(h.Last, name)
	return health.Facts{
		Compaction:          last,
		CompactionSucceeded: latest(h.Succeeded, name),
		CompactionFailed:    latest(h.Failed, name),
		CompactionPartial:   h.Partial,
		CompactionUnknown:   h.Partial && last == nil,
	}
}

func latest(runs map[string]health.Compaction, name string) *health.Compaction {
	run, ok := runs[name]
	if !ok {
		return nil
	}
	return &run
}

func compactionKey(name string) *health.CompactionKey {
	declared, found := compactorPlugin(name)
	if !found {
		return nil
	}
	env, ok := requiredEnv(declared.Manifest.Config)
	if !ok {
		return nil
	}
	_, present := os.LookupEnv(env)
	return &health.CompactionKey{Env: env, Present: present}
}

func requiredEnv(settings []contracts.Setting) (string, bool) {
	for index := range settings {
		if settings[index].Required && settings[index].Env != "" {
			return settings[index].Env, true
		}
	}
	return "", false
}

func compactionRun(name string) probeRun {
	declared, found := compactorPlugin(name)
	if !found || declared.Probe == nil {
		return reports(contracts.ProbeReport{State: contracts.HealthOK})
	}
	return pluginRun(declared.Manifest.Config, declared.Probe, "", os.Getenv)
}

func compactorPlugin(name string) (plugin.Plugin, bool) {
	compactors := plugin.Default.Compactors()
	for index := range compactors {
		if compactors[index].Manifest.Kind == name {
			return compactors[index], true
		}
	}
	return plugin.Plugin{}, false
}
