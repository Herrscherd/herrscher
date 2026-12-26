package health_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestTheTableSaysDisabledOnlyOnTheLineOfADisabledProvider(t *testing.T) {
	off := false
	on := true
	snapshot := health.Snapshot{Checks: []health.Check{
		{Group: health.GroupBackends, Name: "cedar", Report: contracts.ProbeReport{State: contracts.HealthOff}, Facts: health.Facts{Backend: &health.Backend{Enabled: &off}}},
		{Group: health.GroupBackends, Name: "banyan", Report: contracts.ProbeReport{State: contracts.HealthOK}, Facts: health.Facts{Backend: &health.Backend{Enabled: &on}}},
	}}
	out := tableIn(t, i18n.English, snapshot)
	if !lineHolds(out, "cedar", "disabled") {
		t.Errorf("the cedar line does not say disabled:\n%s", out)
	}
	if strings.Contains(lineOf(out, "banyan"), "disabled") {
		t.Errorf("the banyan line says disabled although it is enabled:\n%s", out)
	}
}

func TestTheDisabledMarkIsTranslatedInFrench(t *testing.T) {
	off := false
	snapshot := health.Snapshot{Checks: []health.Check{
		{Group: health.GroupBackends, Name: "cedar", Report: contracts.ProbeReport{State: contracts.HealthOff}, Facts: health.Facts{Backend: &health.Backend{Enabled: &off}}},
	}}
	out := tableIn(t, i18n.French, snapshot)
	if !lineHolds(out, "cedar", "désactivé") || strings.Contains(out, "disabled") {
		t.Errorf("French table does not say désactivé alone:\n%s", out)
	}
}

func lineOf(out, name string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, name) {
			return line
		}
	}
	return ""
}

func lineHolds(out, name, word string) bool {
	return strings.Contains(lineOf(out, name), word)
}
