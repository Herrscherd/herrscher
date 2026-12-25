package healthcheck

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func connectorProbes(connectors []Connector) []health.Probe {
	probes := make([]health.Probe, 0, len(connectors))
	for _, connector := range connectors {
		probes = append(probes, connector.probe())
	}
	return probes
}

func (c Connector) probe() health.Probe {
	name := c.Family + health.ConnectorSuffix
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: name, Facts: health.Facts{Connector: &health.Connector{Name: name}}},
		Run: func(ctx context.Context, _ bool) (contracts.ProbeReport, health.Measured) {
			connected, err := c.Connected()
			if err != nil {
				return contracts.ProbeReport{State: contracts.HealthDegraded, Detail: unexpected(err)}, health.Measured{}
			}
			state, facts := c.toolState(ctx, health.Connector{Name: name, Count: connected})
			return contracts.ProbeReport{State: state}, health.Measured{Connector: &facts}
		},
	}
}

func (c Connector) toolState(ctx context.Context, facts health.Connector) (contracts.HealthState, health.Connector) {
	tool, drives, err := c.Tool(ctx)
	if !drives {
		return contracts.HealthOK, facts
	}
	facts.Command = tool.Command
	if err == nil && tool.Version != "" {
		facts.Version = tool.Version
		return contracts.HealthOK, facts
	}
	facts.Remedy = tool.Remedy
	if facts.Count > 0 {
		return contracts.HealthDegraded, facts
	}
	return contracts.HealthOK, facts
}
