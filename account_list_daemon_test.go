package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/accountlist"
)

func daemonListing(t *testing.T, vendor string) string {
	t.Helper()
	printed, err := json.Marshal(accountlist.List{{Vendor: vendor, Name: "work", State: accountlist.Connected, Facts: accountlist.Facts{Plan: "max"}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(printed)
}

func localListing(vendor string, called *bool) func(context.Context) (contracts.Result, error) {
	return func(context.Context) (contracts.Result, error) {
		*called = true
		return contracts.DataResult(accountlist.List{{Vendor: vendor, Name: "local"}}), nil
	}
}

func forwarding(out string, handled bool, err error) func(context.Context, []string) (string, bool, error) {
	return func(_ context.Context, argv []string) (string, bool, error) {
		if !slices.Equal(argv, []string{"account", "list", "--json"}) {
			return "", false, errors.New("unexpected argv")
		}
		return out, handled, err
	}
}

func TestAccountListShowsTheFactsTheDaemonKnows(t *testing.T) {
	vendor := profileKind(t)
	var localCalled bool
	run := accountListRun(localListing(vendor, &localCalled), daemonAccountList(forwarding(daemonListing(t, vendor), true, nil)))
	res, err := run(context.Background(), command.Input{})
	if err != nil {
		t.Fatal(err)
	}
	listed, ok := res.Data().(accountlist.List)
	if !ok || localCalled || len(listed) != 1 || listed[0].Plan != "max" {
		t.Fatalf("listed = %+v, local called %v; want the daemon's facts", res.Data(), localCalled)
	}
}

func TestAccountListFallsBackToTheLocalListWithoutADaemon(t *testing.T) {
	var localCalled bool
	run := accountListRun(localListing(profileKind(t), &localCalled), daemonAccountList(forwarding("", false, nil)))
	if _, err := run(context.Background(), command.Input{}); err != nil || !localCalled {
		t.Fatalf("local called %v, err %v; want the local list", localCalled, err)
	}
}

func TestAccountListFallsBackWhenTheDaemonFails(t *testing.T) {
	var localCalled bool
	run := accountListRun(localListing(profileKind(t), &localCalled), daemonAccountList(forwarding("", true, errors.New("daemon down"))))
	if _, err := run(context.Background(), command.Input{}); err != nil || !localCalled {
		t.Fatalf("local called %v, err %v; want the local list", localCalled, err)
	}
}

func TestAccountListFallsBackWhenTheDaemonAnswerIsUnreadable(t *testing.T) {
	var localCalled bool
	run := accountListRun(localListing(profileKind(t), &localCalled), daemonAccountList(forwarding("not json", true, nil)))
	if _, err := run(context.Background(), command.Input{}); err != nil || !localCalled {
		t.Fatalf("local called %v, err %v; want the local list", localCalled, err)
	}
}
