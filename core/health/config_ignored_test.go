package health_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestTheConfigLineNamesEachIgnoredValueAndWhatIsReadInstead(t *testing.T) {
	snapshot := health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupCore,
		Name:   health.ServiceConfig,
		Report: contracts.ProbeReport{State: contracts.HealthDegraded},
		Facts: health.Facts{ConfigIgnored: []health.ConfigValue{
			{Key: "compactAt", Value: `"150"`, Reason: "out of range", Fallback: "unset"},
			{Key: "approvals.pluginWrites", Value: `"alow"`, Reason: "the accepted values are allow and ask", Fallback: "ask"},
		}},
	}}}
	raw, err := health.Encode(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	out := tableOf(t, decoded)
	for _, want := range []string{`compactAt "150" read as unset (out of range)`, `approvals.pluginWrites "alow" read as ask (the accepted values are allow and ask)`} {
		if !strings.Contains(out, want) {
			t.Fatalf("table:\n%s\nwant %q", out, want)
		}
	}
	if health.Summarize(decoded.Checks).ExitCode() != health.ExitDegraded {
		t.Fatalf("exit code %v, want degraded while a value is ignored", health.Summarize(decoded.Checks).ExitCode())
	}
}
