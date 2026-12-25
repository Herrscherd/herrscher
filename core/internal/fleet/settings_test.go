package fleet_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func TestOnlyProjectsRefusesAnEmptyListOrANameNoProjectHas(t *testing.T) {
	cases := map[string]struct {
		names []string
		want  error
	}{
		"none":      {want: fleet.ErrNoProjects},
		"space":     {names: []string{"bad name"}, want: fleet.ErrProjectName},
		"slash":     {names: []string{"app/child"}, want: fleet.ErrProjectName},
		"after one": {names: []string{"app", "bad $x"}, want: fleet.ErrProjectName},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := fleet.OnlyProjects(tc.names); !errors.Is(err, tc.want) {
				t.Fatalf("OnlyProjects(%q) = %v, want %v", tc.names, err, tc.want)
			}
		})
	}
}

func TestEveryProjectClearsTheListOfAHost(t *testing.T) {
	host := fleet.Host{Projects: []string{"app"}}
	if err := (fleet.Change{Projects: new(fleet.EveryProject())}).Apply(&host); err != nil {
		t.Fatal(err)
	}
	if len(host.Projects) != 0 || !host.AllProjects {
		t.Fatalf("projects = %q, all = %t, want every project recorded as a choice", host.Projects, host.AllProjects)
	}
}

func TestParseSessionLimitTakesAWholeNumber(t *testing.T) {
	for text, want := range map[string]int{"0": 0, "3": 3} {
		if got, err := fleet.ParseSessionLimit(text); err != nil || got != want {
			t.Errorf("ParseSessionLimit(%q) = %d, %v, want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"-1", "many", ""} {
		if _, err := fleet.ParseSessionLimit(text); !errors.Is(err, fleet.ErrSessionLimit) {
			t.Errorf("ParseSessionLimit(%q) = %v, want fleet.ErrSessionLimit", text, err)
		}
	}
}

func TestChangeKeepsAPriceAndAStartToEphemeralHosts(t *testing.T) {
	started := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	cases := map[string]fleet.Change{
		"price": {Price: &fleet.PriceChange{Amount: new("1.5"), Currency: new("EUR")}},
		"start": {Start: &fleet.StartChange{At: &started}},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if err := change.Apply(&fleet.Host{}); !errors.Is(err, fleet.ErrNotEphemeral) {
				t.Fatalf("on a fixed host the change answered %v, want fleet.ErrNotEphemeral", err)
			}
			if err := change.Apply(&fleet.Host{Ephemeral: true}); err != nil {
				t.Fatalf("on an ephemeral host the change answered %v", err)
			}
		})
	}
}

func TestPriceChangeReplacesOnlyThePartItNames(t *testing.T) {
	cases := map[string]struct {
		change fleet.PriceChange
		want   *fleet.Price
	}{
		"empty amount drops the price":   {change: fleet.PriceChange{Amount: new("")}},
		"currency alone keeps the price": {change: fleet.PriceChange{Currency: new("USD")}, want: &fleet.Price{Amount: "2", Currency: "USD"}},
		"amount alone keeps the unit":    {change: fleet.PriceChange{Amount: new("3")}, want: &fleet.Price{Amount: "3", Currency: "EUR"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			host := fleet.Host{Ephemeral: true, HourlyPrice: &fleet.Price{Amount: "2", Currency: "EUR"}}
			if err := (fleet.Change{Price: &tc.change}).Apply(&host); err != nil {
				t.Fatal(err)
			}
			if tc.want == nil {
				if host.HourlyPrice != nil {
					t.Fatalf("price = %+v, want none", host.HourlyPrice)
				}
				return
			}
			if host.HourlyPrice == nil || *host.HourlyPrice != *tc.want {
				t.Fatalf("price = %+v, want %+v", host.HourlyPrice, tc.want)
			}
		})
	}
}

func TestACurrencyNeedsAPrice(t *testing.T) {
	change := fleet.Change{Price: &fleet.PriceChange{Currency: new("EUR")}}
	if err := change.Apply(&fleet.Host{Ephemeral: true}); !errors.Is(err, fleet.ErrCurrencyAlone) {
		t.Fatalf("a currency on a host without a price answered %v, want fleet.ErrCurrencyAlone", err)
	}
}

func TestAnEmptyStartDropsTheStartTime(t *testing.T) {
	started := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	host := fleet.Host{Ephemeral: true, StartAt: &started}
	if err := (fleet.Change{Start: &fleet.StartChange{}}).Apply(&host); err != nil {
		t.Fatal(err)
	}
	if host.StartAt != nil {
		t.Fatalf("start = %v, want none", host.StartAt)
	}
}

func TestSetNamesAHostThatIsNotRegistered(t *testing.T) {
	desk := deskOn(newStore(t), line{}, withoutSource, wideRounds())
	err := desk.Set(hostName, fleet.Change{MaxSessions: new(2)})
	if missing, ok := errors.AsType[*fleet.NotFoundError](err); !ok || missing.Name != hostName {
		t.Fatalf("set answered %v, want the missing host named", err)
	}
}

func TestSetRefusesAChangeThatNamesNothing(t *testing.T) {
	desk := deskOn(newStore(t, provisionedHost()), line{}, withoutSource, wideRounds())
	if err := desk.Set(hostName, fleet.Change{}); !errors.Is(err, fleet.ErrNothingToChange) {
		t.Fatalf("set answered %v, want fleet.ErrNothingToChange", err)
	}
}

func TestSetReplacesOnlyTheSettingsItNames(t *testing.T) {
	store := newStore(t, provisionedHost())
	only, err := fleet.OnlyProjects([]string{"api", "app"})
	if err != nil {
		t.Fatal(err)
	}
	if setErr := deskOn(store, line{}, withoutSource, wideRounds()).Set(hostName, fleet.Change{Projects: &only, WhenFull: new(fleet.FullWait)}); setErr != nil {
		t.Fatal(setErr)
	}
	host := registered(t, store)
	if !slices.Equal(host.Projects, []string{"api", "app"}) || host.WhenFull != fleet.FullWait || host.Workspace != hostWorkspace {
		t.Fatalf("recorded %+v, want the projects and the policy changed alone", host)
	}
}
