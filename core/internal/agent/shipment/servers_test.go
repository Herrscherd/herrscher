package shipment_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

func mcpSelection() agent.MCPSelection {
	return agent.MCPSelection{Servers: []agent.MCPServer{{Name: "docs", Command: "docs-bin"}}}
}

func workspacesOf(selfToolsOff bool) agent.Workspaces {
	return agent.Workspaces{SelfToolsOff: selfToolsOff}
}

func provisionFromPayload(t *testing.T, dir string, selection agent.MCPSelection) error {
	t.Helper()
	payload, err := shipment.PackServers(backendfixture.Kind, selection, false)
	if err != nil {
		t.Fatal(err)
	}
	return shipment.UnpackServers(t.Context(), workspacesOf, dir, payload)
}

func TestTheServersPayloadRoundTripsTheServersToTheBackend(t *testing.T) {
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Servers) == 0 || document.Servers[0].Name != "docs" {
		t.Fatalf("the backend received %+v, want the server docs", document.Servers)
	}
}

func TestTheServersPayloadBuildsNoLocalFile(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	if _, err := shipment.PackServers(backendfixture.Kind, mcpSelection(), false); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(scratch)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("building the MCP payload left %d entries in TMPDIR", len(entries))
	}
}

func TestUnpackServersRefusesAHandEditedFile(t *testing.T) {
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, backendfixture.WorkspaceFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := provisionFromPayload(t, dir, mcpSelection())
	if err == nil || !strings.Contains(err.Error(), backendfixture.WorkspaceFile) {
		t.Fatalf("the remote provision = %v, want the hand-edited %s named", err, backendfixture.WorkspaceFile)
	}
}

func TestTheServersPayloadCarriesTheSelfToolsSwitchToTheRemoteDaemon(t *testing.T) {
	for _, off := range []bool{true, false} {
		dir := t.TempDir()
		payload, err := shipment.PackServers(backendfixture.Kind, mcpSelection(), off)
		if err != nil {
			t.Fatal(err)
		}
		if err = shipment.UnpackServers(t.Context(), workspacesOf, dir, payload); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
		if err != nil {
			t.Fatal(err)
		}
		var document backendfixture.Workspace
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		served := slices.ContainsFunc(document.Servers, func(server backendfixture.WorkspaceServer) bool { return server.Name == agent.SelfToolsServer })
		if served == off {
			t.Fatalf("the remote workspace serves %s = %v with the switch off = %v", agent.SelfToolsServer, served, off)
		}
	}
}

func TestUnpackServersSaysAPayloadErrorWithoutEchoingIt(t *testing.T) {
	err := shipment.UnpackServers(t.Context(), workspacesOf, t.TempDir(), strings.NewReader(`[{"name":98765432}]`))
	if _, ok := errors.AsType[*redact.PayloadDecodeError](err); !ok {
		t.Fatalf("UnpackServers = %v, want a payload decode error", err)
	}
	if strings.Contains(err.Error(), "98765432") {
		t.Fatalf("the error quotes the payload: %v", err)
	}
}
