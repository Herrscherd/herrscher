package healthcheck

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/health"
)

func TestWaitingSessionIsAskedOnlyWhenTheProbeRefusesTheAccount(t *testing.T) {
	asked := 0
	suite := suiteWith(t, func(n *Needs) {
		n.WaitingSession = func(string, contracts.ProfileName, bool) *health.WaitingSession {
			asked++
			return &health.WaitingSession{Session: "main"}
		}
	})
	cases := []struct {
		code contracts.Code
		want bool
	}{
		{code: contracts.CodeHealthConnected},
		{code: contracts.CodeHealthNotLoggedIn, want: true},
		{code: contracts.CodeHealthCredentialsRefused, want: true},
	}
	for _, tc := range cases {
		report := contracts.ProbeReport{Detail: contracts.Notice{Code: tc.code}}
		got := suite.waitingSession("vendor-a", report, "work", false)
		if (got != nil) != tc.want {
			t.Fatalf("code %v: waiting = %+v, want present %v", tc.code, got, tc.want)
		}
	}
	if asked != 2 {
		t.Fatalf("asked %d times, want only the two refusals", asked)
	}
}

func TestTheNativeAccountIsTheDefaultOnlyWhenNoProfileIs(t *testing.T) {
	registerOnly(t, plugin.Plugin{Manifest: contracts.Manifest{Kind: "cedar", Category: contracts.CategoryBackend}})
	cases := []struct {
		name     string
		profiles []Account
		want     bool
	}{
		{name: "no profile", want: true},
		{name: "a profile that is not the default", profiles: []Account{{Vendor: "cedar", Name: "work"}}, want: true},
		{name: "the default of another vendor", profiles: []Account{{Vendor: "oak", Name: "work", Default: true}}, want: true},
		{name: "a default profile", profiles: []Account{{Vendor: "cedar", Name: "work", Default: true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var asked, native bool
			suite := suiteWith(t, func(needs *Needs) {
				needs.Accounts = stubAccounts{listed: tc.profiles, login: LoggedOut}
				needs.WaitingSession = func(_ string, account contracts.ProfileName, isDefault bool) *health.WaitingSession {
					if account == "" {
						asked, native = true, isDefault
					}
					return nil
				}
			})
			suite.Run(t.Context(), Request{})
			if !asked || native != tc.want {
				t.Fatalf("native default = %v, asked %v, want %v", native, asked, tc.want)
			}
		})
	}
}
