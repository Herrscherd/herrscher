package healthcheck

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func daemonProbe(daemon health.Daemon) health.Probe {
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceDaemon, Facts: health.Facts{Socket: daemon.Socket}},
		Run:   reports(contracts.ProbeReport{State: contracts.HealthOK}),
	}
}

func configProbes(ignored []health.ConfigValue) []health.Probe {
	if len(ignored) == 0 {
		return nil
	}
	return []health.Probe{{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceConfig, Facts: health.Facts{ConfigIgnored: ignored}},
		Run:   reports(contracts.ProbeReport{State: contracts.HealthDegraded}),
	}}
}

func rtkProbe(facts health.RTK) health.Probe {
	state := contracts.HealthOK
	if !facts.Present {
		state = contracts.HealthOff
	}
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceRTK, Facts: health.Facts{RTK: &facts}},
		Run:   reports(contracts.ProbeReport{State: state}),
	}
}

func selfToolsProbe(facts health.SelfTools, ask func(ctx context.Context) (int, error)) health.Probe {
	state := contracts.HealthOK
	if len(facts.Missing) > 0 {
		state = contracts.HealthDegraded
	}
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceSelfTools, Facts: health.Facts{SelfTools: &facts}},
		Run: func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Measured) {
			if !deep || !facts.Enabled || askedByASession(ctx) {
				return contracts.ProbeReport{State: state}, health.Measured{}
			}
			answered, err := ask(ctx)
			if err != nil {
				return contracts.ProbeReport{State: contracts.HealthDegraded, Detail: unexpected(err)}, health.Measured{}
			}
			measured := facts
			measured.Tools = answered
			return contracts.ProbeReport{State: state}, health.Measured{SelfTools: &measured}
		},
	}
}

func askedByASession(ctx context.Context) bool {
	return authz.PrincipalFrom(ctx).Session != ""
}

func interfaceProbes(rejected []RejectedInterface) []health.Probe {
	probes := make([]health.Probe, 0, len(rejected))
	for _, plugin := range rejected {
		probes = append(probes, health.Probe{
			Check: health.Check{Group: health.GroupInterfaces, Name: plugin.Kind},
			Run:   reports(contracts.ProbeReport{State: contracts.HealthDegraded, Detail: contracts.Notice{Code: plugin.Code}}),
		})
	}
	return probes
}

func (s *Suite) keyProbes() []health.Probe {
	if s.needs.Keys == nil {
		return nil
	}
	proxy := s.needs.Keys(s.needs.Now())
	probes := make([]health.Probe, 0, len(proxy.Pools)+1)
	probes = append(probes, proxyProbe(proxy.Listen, len(proxy.Pools)))
	for _, pool := range proxy.Pools {
		probes = append(probes, health.Probe{
			Check: health.Check{Group: health.GroupKeys, Name: pool.Provider, Facts: health.Facts{Listen: proxy.Listen, Pool: &pool.Pool}},
			Run:   reports(contracts.ProbeReport{State: pool.state()}),
		})
	}
	return probes
}

func proxyProbe(listen string, providers int) health.Probe {
	state := contracts.HealthOK
	if providers == 0 {
		state = contracts.HealthOff
	}
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceProxy, Facts: health.Facts{Listen: listen, Providers: providers}},
		Run:   reports(contracts.ProbeReport{State: state}),
	}
}

func (p KeyPool) state() contracts.HealthState {
	switch {
	case p.Keys == 0:
		return contracts.HealthOff
	case p.Overloaded:
		return contracts.HealthDown
	case p.Usable < p.Keys:
		return contracts.HealthDegraded
	}
	return contracts.HealthOK
}
