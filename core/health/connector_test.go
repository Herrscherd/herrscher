package health_test

import (
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/health"
)

func connectorSnapshot(facts health.Connector) health.Snapshot {
	return health.Snapshot{Checks: []health.Check{{
		Group:  health.GroupCore,
		Name:   facts.Name,
		Report: contracts.ProbeReport{State: contracts.HealthOK},
		Facts:  health.Facts{Connector: &facts},
	}}}
}

func TestConnectorFactsSurviveTheWire(t *testing.T) {
	facts := health.Connector{Name: "drives", Version: "copier v1.66.0", Command: "copier", Remedy: "plugin.remedy", Count: 3}
	raw, err := health.Encode(connectorSnapshot(facts))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Checks[0].Facts.Connector; got == nil || *got != facts {
		t.Fatalf("decoded connector facts = %+v, from %s", got, raw)
	}
}

func TestConnectorFactsShowTheVersionAndTheCount(t *testing.T) {
	out := tableOf(t, connectorSnapshot(health.Connector{Name: "drives", Version: "copier v1.66.0", Command: "copier", Count: 3}))
	if !strings.Contains(out, "copier v1.66.0, drives: 3") {
		t.Fatalf("table:\n%s\nwant the version and the count", out)
	}
}

func remedyCatalog(text string) fstest.MapFS {
	entry := `[{"id": "fake.remedy", "description": "Remedy", "other": "` + text + `"}]`
	return fstest.MapFS{"en.json": {Data: []byte(entry)}, "fr.json": {Data: []byte(entry)}}
}

func TestConnectorFactsNameTheCommandThatDidNotRunAndThePluginsRemedy(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	plugin.Default.Register(plugin.Plugin{Manifest: contracts.Manifest{Kind: "fake", Category: contracts.CategoryConnector}, Catalog: remedyCatalog("Install the fake tool.")})
	out := tableOf(t, connectorSnapshot(health.Connector{Name: "drives", Command: "copier", Remedy: "fake.remedy", Count: 0}))
	if !strings.Contains(out, "copier does not run, drives: 0. Install the fake tool.") {
		t.Fatalf("table:\n%s\nwant the command that did not run and the remedy of the plugin", out)
	}
}
