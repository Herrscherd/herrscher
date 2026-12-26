package fleet_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

const listedAccounts = `[{"vendor":"` + backendfixture.Kind + `","name":"work","state":"connected"}]`

func shell(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", script)
}

func accountsRead(t *testing.T, run fleet.Runner, rounds fleet.Rounds) fleet.HostAccounts {
	t.Helper()
	read, err := deskOn(newStore(t, provisionedHost()), line{run: run}, withoutSource, rounds).AccountsOf(t.Context(), hostName)
	if err != nil {
		t.Fatal(err)
	}
	return read
}

func TestAccountsOfAHostAreTheOnesItsHerrscherLists(t *testing.T) {
	remote := &machine{reply: func(ctx context.Context, _ []string) *exec.Cmd { return prints(ctx, listedAccounts) }}
	read := accountsRead(t, scripted(remote.run), wideRounds())
	want := accountlist.List{{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected}}
	if read.Fault != nil || read.Host != hostName || !sameAccounts(read.Accounts, want) {
		t.Fatalf("read = %+v, want %+v on %s", read, want, hostName)
	}
	if asked := remote.steps; len(asked) != 1 || !slices.Equal(asked[0], []string{hostBin, "account", "list", "--json"}) {
		t.Fatalf("the host was asked %q", asked)
	}
}

func TestAccountsSayWhyAHostGaveNone(t *testing.T) {
	brief := wideRounds()
	brief.Probe = stallRound
	for name, test := range map[string]struct {
		answer func(context.Context) *exec.Cmd
		rounds fleet.Rounds
		key    clitext.Key
		cause  string
	}{
		"unreachable": {func(ctx context.Context) *exec.Cmd { return shell(ctx, "echo no route >&2; exit 255") }, wideRounds(), clitext.HostFaultUnreachable, "no route"},
		"stalled":     {stalls, brief, clitext.HostFaultUnreachable, fleet.ErrTimedOut.Error()},
		"refused":     {func(ctx context.Context) *exec.Cmd { return shell(ctx, `printf 'bad\033[31m' >&2; exit 1`) }, wideRounds(), clitext.HostAccountsUnreadable, "bad"},
		"not a list":  {func(ctx context.Context) *exec.Cmd { return prints(ctx, "hello") }, wideRounds(), clitext.HostAccountsUnreadable, "read the listed accounts"},
		"too long":    {func(ctx context.Context) *exec.Cmd { return shell(ctx, "head -c 70000 /dev/zero") }, wideRounds(), clitext.HostAccountsUnreadable, "too long"},
	} {
		t.Run(name, func(t *testing.T) {
			read := accountsRead(t, scripted(func(ctx context.Context, _ []string) *exec.Cmd { return test.answer(ctx) }), test.rounds)
			if read.Fault == nil || read.Fault.Key != test.key || read.Accounts != nil {
				t.Fatalf("read = %+v, want the fault %s", read, test.key)
			}
			if cause := read.Fault.Cause.Error(); !strings.Contains(cause, test.cause) || strings.Contains(cause, "\x1b") {
				t.Fatalf("cause = %q, want %q without any control character", cause, test.cause)
			}
		})
	}
}

func TestAccountsOfAHostWithoutHerrscherSayToProvisionIt(t *testing.T) {
	host := provisionedHost()
	host.Bin, host.Version = "", ""
	remote := &machine{reply: func(ctx context.Context, _ []string) *exec.Cmd { return succeeds(ctx) }}
	read := deskOn(newStore(t, host), line{run: scripted(remote.run)}, withoutSource, wideRounds()).Accounts(t.Context())
	if len(read) != 1 || read[0].Fault == nil || read[0].Fault.Key != clitext.HostCheckNoProvision || len(remote.steps) != 0 {
		t.Fatalf("read = %+v after %q, want the host told apart without a connection", read, remote.steps)
	}
}

func TestAccountsAsksEveryHostSideBySide(t *testing.T) {
	first, second := provisionedHost(), provisionedHost()
	second.Name, second.SSH = "build2", "me@build2"
	arrived, everyone := make(chan struct{}, 2), make(chan struct{})
	go func() {
		<-arrived
		<-arrived
		close(everyone)
	}()
	run := scripted(func(ctx context.Context, _ []string) *exec.Cmd {
		arrived <- struct{}{}
		select {
		case <-everyone:
		case <-ctx.Done():
		}
		return prints(ctx, listedAccounts)
	})
	read := deskOn(newStore(t, first, second), line{run: run}, withoutSource, wideRounds()).Accounts(t.Context())
	if len(read) != 2 || read[0].Fault != nil || read[1].Fault != nil || read[0].Host != hostName || read[1].Host != "build2" {
		t.Fatalf("read = %+v, want both hosts asked at once, sorted by name", read)
	}
}

func TestAccountsOfNamesAHostThatIsNotRegistered(t *testing.T) {
	_, err := deskOn(newStore(t), line{}, withoutSource, wideRounds()).AccountsOf(t.Context(), "nowhere")
	if missing, ok := errors.AsType[*fleet.NotFoundError](err); !ok || missing.Name != "nowhere" {
		t.Fatalf("AccountsOf = %v, want a NotFoundError naming nowhere", err)
	}
}

func sameAccounts(left, right accountlist.List) bool {
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
