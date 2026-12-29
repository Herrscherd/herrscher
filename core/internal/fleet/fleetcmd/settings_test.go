package fleetcmd

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func applied(t *testing.T, args map[string]string) fleet.Host {
	t.Helper()
	change, err := changeOf(command.Input{Args: args})
	if err != nil {
		t.Fatal(err)
	}
	var host fleet.Host
	if err := change.Apply(&host); err != nil {
		t.Fatal(err)
	}
	return host
}

func TestTheSettingsAreReadFromTheFlags(t *testing.T) {
	host := applied(t, map[string]string{
		paramAllowProject: " app, api ,, ",
		paramMaxSessions:  " 3 ",
		paramWhenFull:     string(fleet.FullWait),
		paramEphemeral:    "true",
		paramHourlyPrice:  "1.2345",
		paramCurrency:     "EUR",
		paramStartAt:      "2001-01-01T10:00:00+02:00",
	})
	if !slices.Equal(host.Projects, []string{"app", "api"}) || host.AllProjects {
		t.Fatalf("the projects must be split and trimmed, got %+v", host)
	}
	if host.MaxSessions != 3 || host.WhenFull != fleet.FullWait || !host.Ephemeral {
		t.Fatalf("the limits must be read, got %+v", host)
	}
	if host.HourlyPrice == nil || *host.HourlyPrice != (fleet.Price{Amount: "1.2345", Currency: "EUR"}) {
		t.Fatalf("the price must be kept exactly, got %+v", host.HourlyPrice)
	}
	if want := time.Date(2001, 1, 1, 8, 0, 0, 0, time.UTC); host.StartAt == nil || *host.StartAt != want {
		t.Fatalf("a past start time must be kept in UTC, got %v", host.StartAt)
	}
}

func TestAnEmptyFlagClearsWhatItSets(t *testing.T) {
	startAt := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	host := fleet.Host{Ephemeral: true, StartAt: &startAt, HourlyPrice: &fleet.Price{Amount: "2", Currency: "EUR"}}
	change, err := changeOf(command.Input{Args: map[string]string{paramStartAt: "", paramHourlyPrice: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if err := change.Apply(&host); err != nil {
		t.Fatal(err)
	}
	if host.StartAt != nil || host.HourlyPrice != nil {
		t.Fatalf("an empty flag must clear its setting, got %v and %+v", host.StartAt, host.HourlyPrice)
	}
}

func TestAFlagThatCannotBeReadIsNamed(t *testing.T) {
	cases := map[string]struct {
		args  map[string]string
		field string
		cause error
	}{
		"both project choices": {map[string]string{paramAllowProject: "app", paramAllowAll: "true"}, paramAllowAll, errSetConflict},
		"empty project list":   {map[string]string{paramAllowProject: " , "}, paramAllowProject, fleet.ErrNoProjects},
		"session limit":        {map[string]string{paramMaxSessions: "many"}, paramMaxSessions, fleet.ErrSessionLimit},
		"full policy":          {map[string]string{paramWhenFull: "explode"}, paramWhenFull, fleet.ErrUnknownFullPolicy},
		"ephemeral flag":       {map[string]string{paramEphemeral: "yes"}, paramEphemeral, errEphemeralInvalid},
		"start time":           {map[string]string{paramStartAt: "22/12/2026 09h"}, paramStartAt, errStartAtInvalid},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := changeOf(command.Input{Args: tc.args})
			notice := requireCode(t, err, contracts.CodeInvalidValue)
			if notice.Args[0].Value() != tc.field || !errors.Is(err, tc.cause) {
				t.Fatalf("the refusal must name %s and keep its cause, got %+v: %v", tc.field, notice, err)
			}
		})
	}
}

func TestTheStartCommandIsSplitIntoItsWords(t *testing.T) {
	host := applied(t, map[string]string{paramEphemeral: "true", paramStartCommand: `wake "build one" --fast`})
	if want := []string{"wake", "build one", "--fast"}; !slices.Equal(host.StartCommand, want) {
		t.Fatalf("StartCommand = %q, want %q", host.StartCommand, want)
	}
}

func TestAnEmptyStartCommandClearsIt(t *testing.T) {
	change, err := changeOf(command.Input{Args: map[string]string{paramStartCommand: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if change.StartCommand == nil || len(*change.StartCommand) != 0 {
		t.Fatalf("StartCommand = %v, want an explicit empty list to clear it", change.StartCommand)
	}
}

func TestAStartCommandWithAnOpenQuoteIsRefusedWithoutEchoingIt(t *testing.T) {
	_, err := changeOf(command.Input{Args: map[string]string{paramEphemeral: "true", paramStartCommand: `wake "open-canary`}})
	if !errors.Is(err, fleet.ErrCommandQuote) {
		t.Fatalf("changeOf = %v, want %v", err, fleet.ErrCommandQuote)
	}
	if strings.Contains(err.Error(), "open-canary") {
		t.Fatalf("the refusal echoes the start command: %v", err)
	}
}
