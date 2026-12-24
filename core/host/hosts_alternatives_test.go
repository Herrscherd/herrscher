package host

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func placerWithHosts(t *testing.T, hosts ...fleet.Host) (hostPlacer, *state.State) {
	t.Helper()
	return placerAtVersion(t, "", hosts...)
}

func placerAtVersion(t *testing.T, version string, hosts ...fleet.Host) (hostPlacer, *state.State) {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	for i := range hosts {
		if err := st.AddHost(hosts[i]); err != nil {
			t.Fatal(err)
		}
	}
	p := newHostPlacer(clitext.NewMessages(), testLanguage(), io.Discard, st, testRuntime(t), runner.NewSSHVersion(), "inst", nil, func() string { return version }, agent.Workspaces{})
	p.binaryVerifier = acceptBinary
	return p, st
}

func provisioned(name string) fleet.Host {
	return pinnedForTest(fleet.Host{AllProjects: true, Name: name, SSH: "me@" + name, Workspace: "/srv/work", Bin: "/srv/bin/herrscher"})
}

func offeredNames(err error) []string {
	var alternatives *AlternativesError
	if !errors.As(err, &alternatives) {
		return nil
	}
	offers := alternatives.Offers()
	names := make([]string, 0, len(offers))
	for _, offer := range offers {
		names = append(names, offer.Name)
	}
	return names
}

func TestFullHostUnderRefuseProposesAnotherHost(t *testing.T) {
	full := provisioned("full")
	full.MaxSessions = 1
	spare := provisioned("spare")
	p, st := placerWithHosts(t, full, spare)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "full"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := p.ReadyForSession(t.Context(), "full", "demo", "")
	if !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a full host must still refuse with fleet.ErrFull, got %v", err)
	}
	if got, want := offeredNames(err), []string{"local", "spare"}; !slices.Equal(got, want) {
		t.Fatalf("offers = %v, want %v", got, want)
	}
	text := err.Error()
	if !strings.Contains(text, "session create --name demo --host spare") {
		t.Fatalf("the refusal must give the command that starts the session on spare, got %q", text)
	}
	if strings.Contains(text, "--host full") {
		t.Fatalf("the origin host must never be offered, got %q", text)
	}
}

func TestWaitLimitWithAnotherHostOffersIt(t *testing.T) {
	full := provisioned("full")
	full.MaxSessions = 1
	full.WhenFull = fleet.FullWait
	p, st := placerWithHosts(t, full, provisioned("spare"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "full"}, nil); err != nil {
		t.Fatal(err)
	}
	p.waitLimit, p.pollInterval = 20*time.Millisecond, time.Millisecond
	_, err := p.ReadyForSession(t.Context(), "full", "demo", "")
	if !errors.Is(err, errHostWaitLimit) {
		t.Fatalf("a wait past its limit must keep errHostWaitLimit, got %v", err)
	}
	if got := offeredNames(err); !slices.Contains(got, "spare") {
		t.Fatalf("a wait that timed out must offer the free host, got %v", got)
	}
}

func TestUnreachableHostOffersAnotherHost(t *testing.T) {
	origin := provisioned("origin")
	origin.SSH = "me@herrscher-unreachable.invalid"
	origin.BinSHA256 = strings.Repeat("a", 64)
	p, _ := placerWithHosts(t, origin, provisioned("spare"))
	p.binaryVerifier = runner.VerifyBinaryOver
	_, err := p.ReadyForSession(t.Context(), "origin", "demo", "")
	if !errors.Is(err, errHostUnreachable) {
		t.Fatalf("an unreachable host must keep errHostUnreachable, got %v", err)
	}
	got := offeredNames(err)
	if !slices.Contains(got, "spare") {
		t.Fatalf("an unreachable host must offer the free host, got %v", got)
	}
	if slices.Contains(got, "origin") {
		t.Fatalf("the unreachable origin must never be offered back, got %v", got)
	}
}

func TestOfferExclusions(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	notAllowed := provisioned("notallowed")
	notAllowed.AllProjects, notAllowed.Projects = false, []string{"other"}
	changed := provisioned("changed")
	changed.KeyChanged = "SHA256:new"
	unprovisioned := fleet.Host{AllProjects: true, Name: "bare", SSH: "me@bare", Workspace: "/srv/work"}
	full := provisioned("full")
	full.MaxSessions = 1
	allowed := provisioned("allowed")
	allowed.AllProjects, allowed.Projects = false, []string{"app"}
	p, st := placerWithHosts(t, origin, notAllowed, changed, unprovisioned, full, allowed)
	for _, busy := range []string{"origin", "full"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy-" + busy, Host: busy}, nil); err != nil {
			t.Fatal(err)
		}
	}
	_, err := p.ReadyForSession(t.Context(), "origin", "demo", "app")
	if got, want := offeredNames(err), []string{"allowed", "local"}; !slices.Equal(got, want) {
		t.Fatalf("offers = %v, want %v (no origin, no host off the project list, no changed key, no unprovisioned, no full)", got, want)
	}
}

func TestOffersAreOrderedAndCappedAtThree(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	hosts := []fleet.Host{origin, provisioned("zeta"), provisioned("alpha")}
	hosts[1].MaxSessions = 4
	hosts[2].MaxSessions = 2
	big := provisioned("big")
	big.MaxSessions = 9
	hosts = append(hosts, big, provisioned("nocap"))
	p, st := placerWithHosts(t, hosts...)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := offeredNames(refusedFor(t, p)), []string{"local", "nocap", "big"}; !slices.Equal(got, want) {
		t.Fatalf("offers = %v, want %v: unlimited first then by name, the cap of 3 applied", got, want)
	}
}

func TestOfferOrderPutsUnlimitedFirstThenMostFreeThenName(t *testing.T) {
	offers := []PlacementOffer{
		{Name: "alpha", Free: 2},
		{Name: "zeta", Free: 4},
		{Name: "nocap", Unlimited: true},
		{Name: "beta", Free: 4},
		{Name: "local", Unlimited: true},
	}
	slices.SortStableFunc(offers, compareOffers)
	got := make([]string, 0, len(offers))
	for _, offer := range offers {
		got = append(got, offer.Name)
	}
	if want := []string{"local", "nocap", "beta", "zeta", "alpha"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func refusedFor(t *testing.T, p hostPlacer) error {
	t.Helper()
	_, err := p.ReadyForSession(t.Context(), "origin", "demo", "")
	if err == nil {
		t.Fatal("expected a refusal")
	}
	return err
}

func TestOfferRefusalKeepsErrorsIs(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	p, st := placerWithHosts(t, origin)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	err := refusedFor(t, p)
	if !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("the proposal must not hide fleet.ErrFull, got %v", err)
	}
}

func TestNoOfferWhenTheRefusalIsNotARoomRefusal(t *testing.T) {
	p, _ := placerWithHosts(t, provisioned("spare"))
	_, err := p.ReadyForSession(t.Context(), "missing", "demo", "")
	if err == nil {
		t.Fatal("an unknown host must refuse")
	}
	var alternatives *AlternativesError
	if errors.As(err, &alternatives) {
		t.Fatalf("an unknown host is not a room refusal and must carry no offers: %v", err)
	}
}

func TestCancelledContextDoesNotOffer(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	origin.WhenFull = fleet.FullWait
	p, st := placerWithHosts(t, origin, provisioned("spare"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	p.waitLimit, p.pollInterval = time.Hour, time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	_, err := p.ReadyForSession(ctx, "origin", "demo", "")
	var alternatives *AlternativesError
	if errors.As(err, &alternatives) {
		t.Fatalf("a cancelled wait is not a host refusal and must not offer hosts: %v", err)
	}
}

func TestOffersBuildWithoutContactingAnyHost(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	origin := provisioned("origin")
	origin.MaxSessions = 1
	spare := provisioned("spare")
	spare.BinSHA256 = strings.Repeat("b", 64)
	p, st := placerWithHosts(t, origin, spare)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := offeredNames(refusedFor(t, p)), []string{"local", "spare"}; !slices.Equal(got, want) {
		t.Fatalf("offers = %v, want %v with no ssh available", got, want)
	}
}

func TestAlternativesRenderInFrenchAndEnglish(t *testing.T) {
	err := &AlternativesError{
		messages: clitext.NewMessages(),
		cause:    withDetail(fleet.ErrFull, `host "full" holds its 1 sessions`),
		session:  "demo",
		project:  "app",
		offers:   []PlacementOffer{{Name: "local", Unlimited: true}, {Name: "spare", Free: 2}},
	}
	english := err.Error()
	if !strings.Contains(english, "session create --name demo --host spare --project app` (2 free places)") {
		t.Fatalf("english render lost an offer: %q", english)
	}
	french := err.Phrase(clitext.NewMessages(), i18n.French)
	if !strings.Contains(french, "session create --name demo --host local --project app` (sans plafond)") {
		t.Fatalf("french render lost an offer: %q", french)
	}
	if !strings.Contains(french, "rien ne garantit qu'il réponde") {
		t.Fatalf("french render must say nothing guarantees the host answers: %q", french)
	}
}

func TestEmptyOffersSaySo(t *testing.T) {
	err := &AlternativesError{messages: clitext.NewMessages(), cause: fleet.ErrFull}
	if !strings.Contains(err.Error(), "No other host is offered") {
		t.Fatalf("no offer must say so, got %q", err.Error())
	}
	if !errors.Is(err, fleet.ErrFull) {
		t.Fatal("the empty proposal must keep the cause")
	}
}

func TestOffersAreTypedDataForGateways(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	capped := provisioned("capped")
	capped.MaxSessions = 3
	capped.AllProjects, capped.Projects = false, []string{"app"}
	p, st := placerWithHosts(t, origin, capped)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "other", Host: "capped"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := p.ReadyForSession(t.Context(), "origin", "demo", "app")
	var alternatives *AlternativesError
	if !errors.As(err, &alternatives) {
		t.Fatalf("a refusal for room must carry its offers, got %v", err)
	}
	if alternatives.Session() != "demo" || alternatives.Project() != "app" {
		t.Fatalf("session and project = %q, %q, want demo, app", alternatives.Session(), alternatives.Project())
	}
	want := []PlacementOffer{{Name: fleet.Local, Unlimited: true}, {Name: "capped", Free: 2}}
	if got := alternatives.Offers(); !slices.Equal(got, want) {
		t.Fatalf("offers = %+v, want %+v", got, want)
	}
	alternatives.Offers()[0].Name = "changed"
	if alternatives.Offers()[0].Name != fleet.Local {
		t.Fatal("Offers must return a copy the caller cannot use to change the error")
	}
}

func TestOffersKeepOnlyHostsOfTheSameBuild(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	origin.Version = "v1"
	same := provisioned("same")
	same.Version = "v1"
	older := provisioned("older")
	older.Version = "v0"
	unknown := provisioned("unknown")
	p, st := placerAtVersion(t, "v1", origin, same, older, unknown)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := offeredNames(refusedFor(t, p)), []string{"local", "same"}; !slices.Equal(got, want) {
		t.Fatalf("offers = %v, want %v: another build or an unknown build is never offered", got, want)
	}
}

func TestRefusalWithNoOfferSaysSoThroughTheRealPath(t *testing.T) {
	origin := provisioned("origin")
	origin.MaxSessions = 1
	p, st := placerWithHosts(t, origin, provisioned("spare"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "busy", Host: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := p.ReadyForSession(t.Context(), "origin", "demo", "bad\x1bname")
	if names := offeredNames(err); len(names) != 0 {
		t.Fatalf("a project name that cannot be shown safely must offer nothing, got %v", names)
	}
	if !errors.Is(err, fleet.ErrFull) || !strings.Contains(err.Error(), "No other host is offered") {
		t.Fatalf("the refusal must keep its cause and say no host is offered, got %v", err)
	}
}
