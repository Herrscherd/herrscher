package healthcheck

import (
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func cedarPlugin(declaration *contracts.BackendDeclaration) contracts.Plugin {
	return contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: "cedar", Config: []contracts.Setting{{Key: commandKey, Default: "cedar"}}},
		Declaration: declaration,
	}
}

func TestTheCLIFactsCarryTheProbedVersionAndTheDeclaredInstall(t *testing.T) {
	install := []string{"npm", "install", "-g", "cedar"}
	cases := []struct {
		name        string
		declaration *contracts.BackendDeclaration
		version     string
		wantInstall []string
		wantVersion string
	}{
		{name: "declared install and version", declaration: &contracts.BackendDeclaration{Install: install}, version: "1.4.2", wantInstall: install, wantVersion: "1.4.2"},
		{name: "no declaration", version: "1.4.2", wantVersion: "1.4.2"},
		{name: "no version reported", declaration: &contracts.BackendDeclaration{Install: install}, wantInstall: install},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			suite := New(Needs{})
			got := suite.backendFacts(cedarPlugin(tc.declaration), contracts.ProbeReport{Version: tc.version}, func(string) string { return "" })
			if got.CLI == nil {
				t.Fatal("cli facts absent although the command is set")
			}
			if got.CLI.Version != tc.wantVersion {
				t.Fatalf("version = %q, want %q", got.CLI.Version, tc.wantVersion)
			}
			if !slices.Equal(got.CLI.Install, tc.wantInstall) {
				t.Fatalf("install = %v, want %v", got.CLI.Install, tc.wantInstall)
			}
		})
	}
}

func TestTheConfiguredLanguageIsReadOnlyWhenTheConfigIsReadable(t *testing.T) {
	cases := []struct {
		name  string
		needs func() (string, error)
		want  string
	}{
		{name: "auto stays auto", needs: func() (string, error) { return "auto", nil }, want: "auto"},
		{name: "french", needs: func() (string, error) { return "fr", nil }, want: "fr"},
		{name: "unreadable config", needs: func() (string, error) { return "", errors.New("config unreadable") }, want: ""},
		{name: "no source", needs: nil, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := New(Needs{Language: tc.needs}).configuredLanguage(); got != tc.want {
				t.Fatalf("language = %q, want %q", got, tc.want)
			}
		})
	}
}
