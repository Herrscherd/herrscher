package usage

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/timeline"
)

// OfTurn gives the records of the turn a session just ended: one per model that worked, or none when the turn spent nothing. model is the one of the session, used when the event names none. An error only says that the tool outputs could not be kept: the records stay good to write.
func OfTurn(session string, when time.Time, model string, event contracts.Event, calls []timeline.Call) ([]Record, error) {
	return withToolOutputs(measuredRecords(session, when, model, event), calls)
}

func measuredRecords(session string, when time.Time, model string, event contracts.Event) []Record {
	records := spentRecords(session, when, model, event)
	if len(records) > 0 && len(event.Injected) > 0 {
		records[0].InjectedMeasured = true
		records[0].InjectedTokens = injectedTokens(event.Injected)
	}
	return records
}

func withToolOutputs(records []Record, calls []timeline.Call) ([]Record, error) {
	outputs := timeline.OutputsByTool(calls)
	if len(records) == 0 || len(outputs) == 0 {
		return records, nil
	}
	fitted, err := FitToolOutputs(records[0], outputs)
	if err != nil {
		return records, err
	}
	records[0].ToolOutputs = fitted
	return records, nil
}

func injectedTokens(parts []contracts.InjectedPart) int64 {
	var total int64
	for _, part := range parts {
		total += int64(part.Tokens)
	}
	return total
}

func spentRecords(session string, when time.Time, model string, event contracts.Event) []Record {
	if len(event.Models) == 0 {
		if !spentSomething(event) {
			return nil
		}
		return []Record{{Time: when, Session: session, Model: model, In: int64(event.TokensIn), Out: int64(event.Tokens), CacheRead: int64(event.CacheRead), CacheCreate: int64(event.CacheCreate), Cost: event.Cost}}
	}
	records := make([]Record, 0, len(event.Models))
	for _, spent := range event.Models {
		records = append(records, Record{Time: when, Session: session, Model: spent.Model, In: int64(spent.In), Out: int64(spent.Out), CacheRead: int64(spent.CacheRead), CacheCreate: int64(spent.CacheCreate), Cost: spent.Cost})
	}
	return records
}

func spentSomething(event contracts.Event) bool {
	return event.TokensIn != 0 || event.Tokens != 0 || event.CacheRead != 0 || event.CacheCreate != 0 || event.Cost != 0
}
