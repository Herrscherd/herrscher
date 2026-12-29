package timeline

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

// Kinds of backend events that carry usage.
const (
	BackendKindUsage  = "usage"
	BackendKindResult = "result"
)

// Absorb adds the usage that event reports to spend.
func Absorb(spend *contracts.Spend, event backend.Event) {
	switch event.Kind {
	case BackendKindUsage:
		if ReportsCount(event.OutTokens) {
			spend.Tokens += event.OutTokens
		}
		setInputSide(spend, event)
	case BackendKindResult:
		if ReportsCount(event.OutTokens) {
			spend.Tokens = event.OutTokens
		}
		setInputSide(spend, event)
		if ReportsCount(event.Cost) {
			spend.Cost = event.Cost
		}
		if len(event.Models) > 0 {
			spend.Models = event.Models
		}
	}
}

func setInputSide(spend *contracts.Spend, event backend.Event) {
	if ReportsCount(event.InTokens) {
		spend.TokensIn = event.InTokens
	}
	if ReportsCount(event.CacheRead) {
		spend.CacheRead = event.CacheRead
	}
	if ReportsCount(event.CacheCreate) {
		spend.CacheCreate = event.CacheCreate
	}
}

// SpendOf returns the spend a body carries, false for a body that carries none.
func SpendOf(body contracts.EventBody) (contracts.Spend, bool) {
	switch body := body.(type) {
	case contracts.ChunkEvent:
		return body.Spend, true
	case contracts.ThinkingEvent:
		return body.Spend, true
	case contracts.StatusTextEvent:
		return body.Spend, true
	case contracts.StatusToolEvent:
		return body.Spend, true
	case contracts.ToolDoneEvent:
		return body.Spend, true
	case contracts.ReplyEvent:
		return body.Spend, true
	}
	return contracts.Spend{}, false
}
