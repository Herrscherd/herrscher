package healthcheck

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestTheLoginOfAnAccountDecidesItsReport(t *testing.T) {
	tests := []struct {
		name       string
		accounts   stubAccounts
		want       contracts.HealthState
		wantDetail contracts.Code
	}{
		{name: "signed in", accounts: stubAccounts{login: LoggedIn}, want: contracts.HealthOK, wantDetail: contracts.CodeHealthConnected},
		{name: "signed out", accounts: stubAccounts{login: LoggedOut}, want: contracts.HealthOff, wantDetail: contracts.CodeHealthNotLoggedIn},
		{name: "cannot tell", accounts: stubAccounts{login: LoginUnknown}, want: contracts.HealthUnknown},
		{name: "no profile home", accounts: stubAccounts{loginErr: backend.ErrNoProfileHome}, want: contracts.HealthOff},
		{name: "unreadable answer", accounts: stubAccounts{loginErr: errors.New("boom")}, want: contracts.HealthDown, wantDetail: contracts.CodeHealthUnreachable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			suite := suiteWith(t, func(needs *Needs) { needs.Accounts = tt.accounts })
			report, _ := suite.backendRun(plugin.Plugin{}, "", false, nil)(t.Context(), false)
			if report.State != tt.want || report.Detail.Code != tt.wantDetail {
				t.Fatalf("report = %+v, want %v with %v", report, tt.want, tt.wantDetail)
			}
		})
	}
}

func TestASignedOutAccountNamesTheCommandThatSignsItIn(t *testing.T) {
	suite := suiteWith(t, func(needs *Needs) { needs.Accounts = stubAccounts{login: LoggedOut, command: "sign in "} })
	report, _ := suite.backendRun(plugin.Plugin{}, "work", false, nil)(t.Context(), false)
	want := contracts.Notice{Code: contracts.CodeHealthRemedyRun, Args: []contracts.Arg{contracts.Text("Command", "sign in work")}}
	if !sameNotice(report.Remedy, want) {
		t.Fatalf("remedy = %+v, want %+v", report.Remedy, want)
	}
}

func TestASignedOutAccountWithoutASignInCommandHasNoRemedy(t *testing.T) {
	suite := suiteWith(t, func(needs *Needs) {
		needs.Accounts = stubAccounts{login: LoggedOut, signInErr: backend.ErrNoProfileHome}
	})
	report, _ := suite.backendRun(plugin.Plugin{}, "", false, nil)(t.Context(), false)
	if report.State != contracts.HealthOff || report.Remedy.Code != (contracts.Notice{}).Code {
		t.Fatalf("report = %+v, want off without a remedy", report)
	}
}
