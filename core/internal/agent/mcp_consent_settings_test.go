package agent

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	settingsProbeKind = "settingsprobe"
	settingsProbeFile = ".claude/settings.json"
	trackedSettings   = `{"model":"repo"}`
)

func settingsWritingAgent(t *testing.T) Agent {
	t.Helper()
	if _, declared := declaration.Of(settingsProbeKind); !declared {
		backendfixture.DeclareWritingSettings(&contracts.Default, settingsProbeKind, settingsProbeFile)
	}
	profile := profiledAgent(t, "")
	profile.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	profile.Backend = settingsProbeKind
	return profile
}

func TestMaterializeRegeneratesATrackedSettingsFileOnlyOnceTheOperatorAccepts(t *testing.T) {
	profile := settingsWritingAgent(t)
	wt := t.TempDir()
	trackProviderFile(t, wt, settingsProbeFile, []byte(trackedSettings))
	ctx, asked := recordingConsent(func(rel string) bool { return rel == settingsProbeFile })
	if err := (Workspaces{}).Materialize(ctx, profile, wt, testHerrscherBin); err != nil {
		t.Fatalf("Materialize with consent = %v", err)
	}
	if !slices.Equal(*asked, []string{settingsProbeFile}) {
		t.Fatalf("consent asked for %v, want %s", *asked, settingsProbeFile)
	}
	if got := readFile(t, filepath.Join(wt, settingsProbeFile)); got == trackedSettings {
		t.Fatalf("the accepted %s kept the tracked content", settingsProbeFile)
	}
}

func TestMaterializeKeepsATrackedSettingsFileTheOperatorRefuses(t *testing.T) {
	profile := settingsWritingAgent(t)
	wt := t.TempDir()
	trackProviderFile(t, wt, settingsProbeFile, []byte(trackedSettings))
	ctx, asked := recordingConsent(func(string) bool { return false })
	err := (Workspaces{}).Materialize(ctx, profile, wt, testHerrscherBin)
	refused, ok := errors.AsType[*TrackedFileError](err)
	if !ok || refused.Path != settingsProbeFile {
		t.Fatalf("Materialize = %v, want TrackedFileError for %s", err, settingsProbeFile)
	}
	if !slices.Equal(*asked, []string{settingsProbeFile}) {
		t.Fatalf("consent asked for %v, want %s", *asked, settingsProbeFile)
	}
	if got := readFile(t, filepath.Join(wt, settingsProbeFile)); got != trackedSettings {
		t.Fatalf("the refused %s was rewritten: %s", settingsProbeFile, got)
	}
}
