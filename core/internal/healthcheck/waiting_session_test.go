package healthcheck

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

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
