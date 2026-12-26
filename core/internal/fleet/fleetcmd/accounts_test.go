package fleetcmd

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func listing(ctx context.Context, _ []string) *exec.Cmd {
	return prints(ctx, `[{"vendor":"`+backendfixture.Kind+`","name":"work","default":true,"state":"disconnected"}]`)
}

func TestAccountsShowEachHostThenItsAccounts(t *testing.T) {
	r := newRig(t, link{run: listing}, provisioned(), openHost("bare"))
	want := strings.Join([]string{
		"bare: " + said(i18n.English, clitext.HostCheckNoProvision, clitext.Params{clitext.ParamHost: "bare"}),
		hostName,
		"  testbackend work       not connected (default)",
	}, "\n")
	if text := r.must(t, verbAccounts, nil); text != want {
		t.Fatalf("accounts =\n%s\nwant\n%s", text, want)
	}
}

func TestAccountsAsJSONCarriesTheStatesAndTheErrors(t *testing.T) {
	var hosts []hostAccountsView
	newRig(t, link{run: listing}, provisioned(), openHost("bare")).json(t, verbAccounts, nil, &hosts)
	if len(hosts) != 2 || hosts[0].Error == "" || hosts[1].Error != "" || len(hosts[1].Accounts) != 1 || hosts[1].Accounts[0].State != accountlist.Disconnected {
		t.Fatalf("hosts = %+v, want an error on the first and an account on the second", hosts)
	}
	if hosts[0].Accounts == nil {
		t.Fatal("accounts of a host in error = null, want an empty list")
	}
}

func TestAccountsOfOneHostAsksThatHostAlone(t *testing.T) {
	text := newRig(t, link{run: listing}, provisioned(), openHost("bare")).must(t, verbAccounts, named())
	if !strings.HasPrefix(text, hostName) || strings.Contains(text, "bare") {
		t.Fatalf("accounts =\n%s\nwant %s alone", text, hostName)
	}
}

func TestAccountsWithoutAnyHostSaysSo(t *testing.T) {
	if text := newRig(t, link{run: listing}).must(t, verbAccounts, nil); text != said(i18n.English, clitext.HostAccountsNoHost, nil) {
		t.Fatalf("accounts = %q", text)
	}
}
