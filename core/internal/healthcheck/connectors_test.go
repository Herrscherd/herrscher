package healthcheck

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/health"
)

func TestAConnectorIsDegradedOnlyWhenAnInstanceNeedsItsCommand(t *testing.T) {
	working := connector.Tool{Command: "alpha", Version: "1.2.0", Remedy: "alpha.remedy"}
	broken := connector.Tool{Command: "alpha", Remedy: "alpha.remedy"}
	tests := []struct {
		name      string
		connected int
		tool      connector.Tool
		drives    bool
		toolErr   error
		want      contracts.HealthState
		wantFacts health.Connector
	}{
		{name: "no command to drive", connected: 1, want: contracts.HealthOK, wantFacts: health.Connector{Count: 1}},
		{name: "no instance, no command", tool: broken, drives: true, want: contracts.HealthOK, wantFacts: health.Connector{Command: "alpha", Remedy: "alpha.remedy"}},
		{name: "an instance, no command", connected: 1, tool: broken, drives: true, want: contracts.HealthDegraded, wantFacts: health.Connector{Count: 1, Command: "alpha", Remedy: "alpha.remedy"}},
		{name: "an instance, a failing command", connected: 1, tool: working, drives: true, toolErr: errors.New("boom"), want: contracts.HealthDegraded, wantFacts: health.Connector{Count: 1, Command: "alpha", Remedy: "alpha.remedy"}},
		{name: "an instance and its command", connected: 1, tool: working, drives: true, want: contracts.HealthOK, wantFacts: health.Connector{Count: 1, Command: "alpha", Version: "1.2.0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := Connector{
				Family:    "alpha",
				Connected: func() (int, error) { return tt.connected, nil },
				Tool: func(context.Context) (connector.Tool, bool, error) {
					return tt.tool, tt.drives, tt.toolErr
				},
			}
			report, measured := conn.probe().Run(t.Context(), false)
			tt.wantFacts.Name = "alpha" + health.ConnectorSuffix
			if report.State != tt.want || measured.Connector == nil || *measured.Connector != tt.wantFacts {
				t.Fatalf("report = %+v, facts = %+v, want %v with %+v", report, measured.Connector, tt.want, tt.wantFacts)
			}
		})
	}
}

func TestAConnectorWhoseInstancesAreUnreadableIsDegraded(t *testing.T) {
	conn := Connector{Family: "alpha", Connected: func() (int, error) { return 0, errors.New("boom") }}
	report, measured := conn.probe().Run(t.Context(), false)
	if report.State != contracts.HealthDegraded || report.Detail.Code != contracts.CodeUnexpected || measured.Connector != nil {
		t.Fatalf("report = %+v, facts = %+v, want degraded with the reason", report, measured.Connector)
	}
}
