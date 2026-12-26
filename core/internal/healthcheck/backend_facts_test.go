package healthcheck

import (
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func commandSettings(def string) []contracts.Setting {
	return []contracts.Setting{{Key: "cmd", Env: "CEDAR_CMD", Default: def}}
}

func executable(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cedar-tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheCommandOfAProviderComesFromItsSettingAndTheEnvironmentWins(t *testing.T) {
	tool := executable(t)
	settings := commandSettings(tool + " --fast")

	fromDefault := cliFacts(settings, func(string) string { return "" })
	if fromDefault == nil || fromDefault.Command != tool || fromDefault.Origin != health.CLIFromDefault || fromDefault.Path != tool {
		t.Fatalf("default cli = %+v, want %s from the default with its path", fromDefault, tool)
	}

	fromEnv := cliFacts(settings, func(name string) string {
		if name == "CEDAR_CMD" {
			return "/nonexistent/cedar-other --slow"
		}
		return ""
	})
	if fromEnv == nil || fromEnv.Command != "/nonexistent/cedar-other" || fromEnv.Origin != health.CLIFromEnv {
		t.Fatalf("env cli = %+v, want the environment command", fromEnv)
	}
	if fromEnv.Path != "" {
		t.Fatalf("a command that does not resolve has path %q, want it absent", fromEnv.Path)
	}
}

func TestAProviderWithoutACommandSettingHasNoCLIFact(t *testing.T) {
	if got := cliFacts([]contracts.Setting{{Key: "model", Default: "x"}}, func(string) string { return "" }); got != nil {
		t.Fatalf("cli = %+v, want none", got)
	}
}

func TestLoginIsReadFromTheReportOnlyWhenItIsKnown(t *testing.T) {
	cases := []struct {
		code contracts.Code
		want health.Login
	}{
		{contracts.CodeHealthConnected, health.LoginConnected},
		{contracts.CodeHealthNotLoggedIn, health.LoginSignedOut},
	}
	for _, tc := range cases {
		if got := loginOf(contracts.ProbeReport{Detail: contracts.Notice{Code: tc.code}}); got != tc.want {
			t.Fatalf("loginOf(%v) = %q, want %q", tc.code, got, tc.want)
		}
	}
	if got := loginOf(contracts.ProbeReport{Detail: contracts.Notice{Code: contracts.CodeHealthRemedyRun}}); got != "" {
		t.Fatalf("loginOf of an unrelated notice = %q, want unknown", got)
	}
}
