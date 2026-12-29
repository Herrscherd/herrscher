package fleetcmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func requireNames(t *testing.T, err error, wanted ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("the command must be refused")
	}
	for _, want := range wanted {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must contain %q, got %q", want, err.Error())
		}
	}
}

func carrying(t *testing.T, r rig, host string, sessions ...string) {
	t.Helper()
	for _, name := range sessions {
		session := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1", Incarnation: name, Host: host}
		if err := r.store.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCheckOfAnUnknownHostNamesTheOnesThatExist(t *testing.T) {
	_, err := newRig(t, link{run: obeying}, openHost(hostName)).run(t, verbCheck, named(paramName, "ghost"))
	requireNames(t, err, hostName)
}

func TestForgetNamesTheCommandThatClosesEachSession(t *testing.T) {
	r := newRig(t, link{run: obeying}, openHost(hostName))
	carrying(t, r, hostName, "alpha", "beta")
	_, err := r.run(t, verbForget, named())
	requireNames(t, err, "herrscher session close --name alpha", "herrscher session close --name beta")
	if _, ok := r.store.FindHost(hostName); !ok {
		t.Fatal("a host that carries sessions must stay registered")
	}
}

func TestForgetWithoutANameTakesTheOnlyHost(t *testing.T) {
	r := newRig(t, link{run: obeying}, openHost(hostName))
	carrying(t, r, "", "here")
	if text := r.must(t, verbForget, nil); text != "forgot build1" {
		t.Fatalf("forget answered %q", text)
	}
	if _, ok := r.store.FindHost(hostName); ok {
		t.Fatal("the only host must be forgotten, whatever runs on this machine")
	}
}

func TestForgetWithoutANameAsksWhichOfSeveralHosts(t *testing.T) {
	r := newRig(t, link{run: obeying}, openHost(hostName), openHost("build2"))
	_, err := r.run(t, verbForget, nil)
	requireNames(t, err, "herrscher host rm --name <name>", hostName, "build2")
	if len(r.store.SnapshotHosts()) != 2 {
		t.Fatal("a refused command must leave every host registered")
	}
}

func TestProvisionPastItsLimitNamesTheLimit(t *testing.T) {
	r := newRig(t, link{run: stalled}, provisioned())
	r.needs.ProvisionLimit = 50 * time.Millisecond
	_, err := commands{Needs: r.needs}.provisionRun(t.Context(), command.Input{Args: named()})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("provision past its limit answered %v, want the deadline", err)
	}
	if told, ok := errors.AsType[*localized.Error](err); !ok || string(told.Key()) != string(clitext.ProvisionDeadline) {
		t.Fatalf("provision past its limit answered %v, want the deadline message", err)
	}
	requireNames(t, err, "50ms")
}

func TestProvisionSaysWhatItInstalled(t *testing.T) {
	want := "provisioned build1 with herrscher abc1234 (linux/amd64)"
	if text := newRig(t, link{run: obeying}, openHost(hostName)).must(t, verbProvision, named()); text != want {
		t.Fatalf("provision answered %q, want %q", text, want)
	}
}

func TestTrustShowsTheKeyThenPinsIt(t *testing.T) {
	r := newRig(t, link{run: obeying}, openHost(hostName))
	if text := r.must(t, verbTrust, named()); !strings.Contains(text, pinnedKey) {
		t.Fatalf("the key to confirm must be shown, got %q", text)
	}
	if host, _ := r.store.FindHost(hostName); host.HostKey != "" {
		t.Fatalf("a key that is not confirmed must not be pinned, got %+v", host)
	}
	r.must(t, verbTrust, named(paramHostKey, pinnedKey))
	if host, _ := r.store.FindHost(hostName); host.HostKey != pinnedKey {
		t.Fatalf("a confirmed key must be pinned, got %+v", host)
	}
}

func TestSetChangesOnlyWhatIsGiven(t *testing.T) {
	r := newRig(t, link{run: obeying}, openHost(hostName))
	r.must(t, verbSet, named(paramMaxSessions, "2"))
	if host, _ := r.store.FindHost(hostName); host.MaxSessions != 2 || !host.AllProjects {
		t.Fatalf("only the session limit must change, got %+v", host)
	}
}

func TestSetNamesTheFieldTheHostRefuses(t *testing.T) {
	cases := map[string]struct {
		host  fleet.Host
		args  map[string]string
		field string
	}{
		"price on a fixed host":    {openHost(hostName), named(paramHourlyPrice, "1.5", paramCurrency, "EUR"), paramEphemeral},
		"scientific amount":        {openHost(hostName), named(paramEphemeral, "true", paramHourlyPrice, "1e3", paramCurrency, "EUR"), paramHourlyPrice},
		"lowercase currency":       {openHost(hostName), named(paramEphemeral, "true", paramHourlyPrice, "1.5", paramCurrency, "eur"), paramCurrency},
		"currency without a price": {openHost(hostName), named(paramEphemeral, "true", paramCurrency, "EUR"), paramCurrency},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := newRig(t, link{run: obeying}, tc.host).run(t, verbSet, tc.args)
			notice := requireCode(t, err, contracts.CodeInvalidValue)
			if notice.Args[0].Value() != tc.field {
				t.Fatalf("the notice names %v, want %s", notice.Args[0].Value(), tc.field)
			}
		})
	}
}
