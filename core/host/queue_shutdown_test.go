package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func abandonedTexts(events []contracts.Event) []string {
	var texts []string
	for idx := range events {
		if events[idx].Body.Type() == contracts.EventAbandoned {
			texts = append(texts, eventview.Of(events[idx]).Text)
		}
	}
	return texts
}
