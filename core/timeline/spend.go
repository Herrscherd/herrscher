package timeline

import contracts "github.com/Herrscherd/herrscher-contracts"

// The kinds of the backend events that carry what a turn spent.
const (
	BackendKindUsage  = "usage"
	BackendKindResult = "result"
)

// Spend is what a turn has spent so far, as its backend reports it. The zero value is a turn that spent nothing.
type Spend struct {
	Cost        float64
	Output      int
	Input       int
	CacheRead   int
	CacheCreate int
	Models      []contracts.ModelUsage
}

// Absorb counts one backend event: a usage adds its output, the final result replaces the running total, and a figure the event does not report keeps the earlier one.
func (s *Spend) Absorb(event contracts.BackendEvent) {
	switch event.Kind {
	case BackendKindUsage:
		if ReportsCount(event.OutTokens) {
			s.Output += event.OutTokens
		}
		s.setInputSide(event)
	case BackendKindResult:
		if ReportsCount(event.OutTokens) {
			s.Output = event.OutTokens
		}
		s.setInputSide(event)
		if ReportsCount(event.Cost) {
			s.Cost = event.Cost
		}
		if len(event.Models) > 0 {
			s.Models = event.Models
		}
	}
}

func (s *Spend) setInputSide(event contracts.BackendEvent) {
	if ReportsCount(event.InTokens) {
		s.Input = event.InTokens
	}
	if ReportsCount(event.CacheRead) {
		s.CacheRead = event.CacheRead
	}
	if ReportsCount(event.CacheCreate) {
		s.CacheCreate = event.CacheCreate
	}
}

// Event returns the spend as the token and cost fields of an event.
func (s *Spend) Event() contracts.Event {
	return contracts.Event{Cost: s.Cost, Tokens: s.Output, TokensIn: s.Input, CacheRead: s.CacheRead, CacheCreate: s.CacheCreate, Models: s.Models}
}
