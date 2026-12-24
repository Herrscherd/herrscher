package connectors

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	occupationLimit     = 200
	maxOccupationWindow = 31 * 24 * time.Hour
)

// Agenda knows when the host is already taken.
type Agenda interface {
	// Occupations lists what takes the host from from, included, to until, excluded, in time order. It stops at limit and reports whether more remained.
	Occupations(from, until time.Time, limit int) ([]contracts.Occupation, bool)
}

// Planned is the service that hands the occupations of agenda to the operations that declare a window of them.
func (s Service) Planned(agenda Agenda) Service {
	s.agenda = agenda
	return s
}

func (s Service) occupations(spec contracts.OperationSpec, request Request) ([]contracts.Occupation, bool) {
	if spec.Occupations == nil || s.agenda == nil {
		return nil, false
	}
	from, err := time.Parse(time.RFC3339, request.Values[spec.Occupations.From])
	if err != nil {
		return nil, false
	}
	until, err := time.Parse(time.RFC3339, request.Values[spec.Occupations.To])
	if err != nil || until.Before(from) || until.Sub(from) > maxOccupationWindow {
		return nil, false
	}
	return s.agenda.Occupations(from, until, occupationLimit)
}
