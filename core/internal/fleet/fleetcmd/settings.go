package fleetcmd

import (
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func changeOf(input command.Input) (fleet.Change, error) {
	var change fleet.Change
	for _, read := range []func(command.Input, *fleet.Change) error{readProjects, readMaxSessions, readWhenFull, readEphemeral, readStart, readStartCommand} {
		if err := read(input, &change); err != nil {
			return fleet.Change{}, err
		}
	}
	readPrice(input, &change)
	return change, nil
}

func readProjects(input command.Input, change *fleet.Change) error {
	raw, named := input.Lookup(paramAllowProject)
	every := input.Bool(paramAllowAll)
	switch {
	case named && every:
		return refusedField(paramAllowAll, "", errSetConflict)
	case every:
		change.Projects = new(fleet.EveryProject())
	case named:
		access, err := fleet.OnlyProjects(listed(raw))
		if err != nil {
			return refusedField(paramAllowProject, raw, err)
		}
		change.Projects = &access
	}
	return nil
}

func listed(raw string) []string {
	var names []string
	for part := range strings.SplitSeq(raw, ",") {
		if name := strings.TrimSpace(part); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func readMaxSessions(input command.Input, change *fleet.Change) error {
	raw, given := input.Lookup(paramMaxSessions)
	if !given {
		return nil
	}
	limit, err := fleet.ParseSessionLimit(strings.TrimSpace(raw))
	if err != nil {
		return refusedField(paramMaxSessions, raw, err)
	}
	change.MaxSessions = &limit
	return nil
}

func readWhenFull(input command.Input, change *fleet.Change) error {
	raw, given := input.Lookup(paramWhenFull)
	if !given {
		return nil
	}
	policy, err := fleet.ParseFullPolicy(strings.TrimSpace(raw))
	if err != nil {
		return refusedField(paramWhenFull, raw, err)
	}
	change.WhenFull = &policy
	return nil
}

func readEphemeral(input command.Input, change *fleet.Change) error {
	raw, given := input.Lookup(paramEphemeral)
	if !given {
		return nil
	}
	flag := strings.TrimSpace(raw)
	if flag != strconv.FormatBool(true) && flag != strconv.FormatBool(false) {
		return refusedField(paramEphemeral, raw, errEphemeralInvalid)
	}
	change.Ephemeral = new(flag == strconv.FormatBool(true))
	return nil
}

func readStartCommand(input command.Input, change *fleet.Change) error {
	raw, given := input.Lookup(paramStartCommand)
	if !given {
		return nil
	}
	argv, err := fleet.SplitCommand(raw)
	if err != nil {
		return refusedWith(err, contracts.CodeInvalidValue, contracts.Text("Field", paramStartCommand))
	}
	change.StartCommand = &argv
	return nil
}

func readPrice(input command.Input, change *fleet.Change) {
	amount, currency := trimmed(input, paramHourlyPrice), trimmed(input, paramCurrency)
	if amount == nil && currency == nil {
		return
	}
	change.Price = &fleet.PriceChange{Amount: amount, Currency: currency}
}

func trimmed(input command.Input, param string) *string {
	raw, given := input.Lookup(param)
	if !given {
		return nil
	}
	return new(strings.TrimSpace(raw))
}

func readStart(input command.Input, change *fleet.Change) error {
	raw, given := input.Lookup(paramStartAt)
	if !given {
		return nil
	}
	text := strings.TrimSpace(raw)
	if text == "" {
		change.Start = &fleet.StartChange{}
		return nil
	}
	startAt, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return refusedField(paramStartAt, raw, errStartAtInvalid)
	}
	change.Start = &fleet.StartChange{At: new(startAt.UTC())}
	return nil
}
