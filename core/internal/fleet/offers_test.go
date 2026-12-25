package fleet_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const askedHost = "asked"

func only(host fleet.Host, project string) fleet.Host {
	host.AllProjects, host.Projects = false, []string{project}
	return host
}

func versioned(host fleet.Host, version string) fleet.Host {
	host.Version = version
	return host
}

func refusedWith(t *testing.T, placement *fleet.Placement, store *state.State, project string) *fleet.AlternativesError {
	t.Helper()
	request := fleet.Request{Host: askedHost, Session: "demo", Project: project}
	err := placement.AdmitOrOffer(t.Context(), request, placeIn(store))
	refusal, ok := errors.AsType[*fleet.AlternativesError](err)
	if !ok {
		t.Fatalf("a refusal for room must carry the other hosts, got %v", err)
	}
	if refusal.Request != request {
		t.Fatalf("the refusal is about %+v, want %+v", refusal.Request, request)
	}
	return refusal
}

func TestAFullHostOffersTheOthersBestFirst(t *testing.T) {
	cases := []struct {
		name    string
		version string
		project string
		hosts   []fleet.Host
		busy    []string
		want    []fleet.Offer
	}{
		{
			name:  "unlimited hosts by name, then the most free, three at most",
			hosts: []fleet.Host{capped("alpha", 2), capped("big", 9), placeable("nocap")},
			want:  []fleet.Offer{{Name: fleet.Local, Unlimited: true}, {Name: "nocap", Unlimited: true}, {Name: "big", Free: 9}},
		},
		{
			name:  "as many free places go by name",
			hosts: []fleet.Host{capped("alpha", 2), capped("zeta", 4), capped("beta", 4)},
			want:  []fleet.Offer{{Name: fleet.Local, Unlimited: true}, {Name: "beta", Free: 4}, {Name: "zeta", Free: 4}},
		},
		{
			name:    "taken places are counted",
			project: "app",
			hosts:   []fleet.Host{only(capped("spare", 3), "app"), capped("full", 1)},
			busy:    []string{"spare", "full"},
			want:    []fleet.Offer{{Name: fleet.Local, Unlimited: true}, {Name: "spare", Free: 2}},
		},
		{
			name:    "a host that would refuse the session is left out",
			project: "app",
			hosts: []fleet.Host{
				only(placeable("other"), "site"),
				{Name: "bare", SSH: "me@bare", AllProjects: true},
				{Name: "changed", SSH: "me@changed", Bin: hostBin, AllProjects: true, KeyChanged: otherKey},
			},
			want: []fleet.Offer{{Name: fleet.Local, Unlimited: true}},
		},
		{
			name:    "another build or an unknown one is left out",
			version: "v1",
			hosts:   []fleet.Host{versioned(placeable("same"), "v1"), versioned(placeable("older"), "v0"), placeable("unknown")},
			want:    []fleet.Offer{{Name: fleet.Local, Unlimited: true}, {Name: "same", Unlimited: true}},
		},
		{
			name:    "a project name that cannot be shown offers nothing",
			project: "bad\x1bname",
			hosts:   []fleet.Host{placeable("spare")},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newStore(t, append(tc.hosts, versioned(capped(askedHost, 1), tc.version))...)
			for _, host := range append(tc.busy, askedHost) {
				occupy(t, store, "busy-"+host, host)
			}
			refusal := refusedWith(t, placementOn(store, building(tc.version)), store, tc.project)
			if !errors.Is(refusal, fleet.ErrFull) {
				t.Fatalf("the offers must not hide the cause, got %v", refusal)
			}
			if !slices.Equal(refusal.Offers, tc.want) {
				t.Fatalf("offers = %+v, want %+v", refusal.Offers, tc.want)
			}
		})
	}
}

func TestAnUnreachableHostOffersTheOthers(t *testing.T) {
	store := newStore(t, placeable(askedHost), placeable("spare"))
	refusal := refusedWith(t, placementOn(store, verifying(sshCutOff)), store, "")
	want := []fleet.Offer{{Name: fleet.Local, Unlimited: true}, {Name: "spare", Unlimited: true}}
	if !errors.Is(refusal, fleet.ErrUnreachable) || !slices.Equal(refusal.Offers, want) {
		t.Fatalf("refusal = %v with %+v, want ErrUnreachable with %+v", refusal.Cause, refusal.Offers, want)
	}
}

func TestAnOfferIsMadeWithoutReachingAnyOtherHost(t *testing.T) {
	store := newStore(t, placeable(askedHost), placeable("spare"))
	var reached []string
	placement := placementOn(store, verifying(func(ctx context.Context, transport runner.SSH, bin, digest string) error {
		reached = append(reached, transport.Target)
		return sshCutOff(ctx, transport, bin, digest)
	}))
	refusal := refusedWith(t, placement, store, "")
	if !errors.Is(refusal, fleet.ErrUnreachable) {
		t.Fatalf("refusal = %v, want ErrUnreachable", refusal.Cause)
	}
	if want := []string{placeable(askedHost).SSH}; !slices.Equal(reached, want) {
		t.Fatalf("hosts reached = %q, want only %q", reached, want)
	}
}

func TestAWaitPastItsLimitOffersTheOthers(t *testing.T) {
	store := newStore(t, queued(askedHost), placeable("spare"))
	occupy(t, store, "busy", askedHost)
	refusal := refusedWith(t, placementOn(store, waitingFor(shortWait)), store, "")
	if !errors.Is(refusal, fleet.ErrWaitLimit) || len(refusal.Offers) != 2 {
		t.Fatalf("refusal = %v with %+v, want ErrWaitLimit with two offers", refusal.Cause, refusal.Offers)
	}
}

func TestNothingIsOfferedWhenRoomIsNotTheProblem(t *testing.T) {
	changed := placeable(askedHost)
	changed.KeyChanged = otherKey
	store := newStore(t, changed, queued("waiting"), placeable("spare"))
	occupy(t, store, "busy", "waiting")
	cancelled, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()
	cases := []struct {
		name string
		host string
		ctx  func() context.Context
	}{
		{"unknown host", "missing", t.Context},
		{"changed key", askedHost, t.Context},
		{"cancelled wait", "waiting", func() context.Context { return cancelled }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := placementOn(store, nil).AdmitOrOffer(tc.ctx(), fleet.Request{Host: tc.host, Session: "demo"}, placeIn(store))
			if err == nil {
				t.Fatal("the session must be refused")
			}
			if _, ok := errors.AsType[*fleet.AlternativesError](err); ok {
				t.Fatalf("this refusal must offer no other host: %v", err)
			}
		})
	}
}

func TestOffersAreSaidWithTheCommandThatTakesThem(t *testing.T) {
	refusal := &fleet.AlternativesError{
		Cause:   fmt.Errorf("%w: host %q holds its 1 sessions", fleet.ErrFull, askedHost),
		Request: fleet.Request{Host: askedHost, Session: "demo", Project: "app"},
		Offers:  []fleet.Offer{{Name: fleet.Local, Unlimited: true}, {Name: "spare", Free: 2}},
	}
	if said := refusal.Error(); !strings.Contains(said, "session create --name demo --host spare --project app` (2 free places)") {
		t.Fatalf("the English refusal lost an offer: %q", said)
	}
	said := refusal.Phrase(clitext.NewMessages(), i18n.French)
	for _, want := range []string{"session create --name demo --host local --project app` (sans plafond)", "rien ne garantit qu'il réponde"} {
		if !strings.Contains(said, want) {
			t.Fatalf("the French refusal must say %q, got %q", want, said)
		}
	}
	refusal.Request.Project = ""
	if said := refusal.Error(); !strings.Contains(said, "session create --name demo --host spare` (2 free places)") {
		t.Fatalf("a session with no project must be offered without one: %q", said)
	}
	refusal.Offers = nil
	if said := refusal.Error(); !strings.Contains(said, "No other host is offered") || !errors.Is(refusal, fleet.ErrFull) {
		t.Fatalf("a refusal with no offer must say so and keep its cause, got %q", said)
	}
}
