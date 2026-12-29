package host

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	contracts "github.com/Herrscherd/herrscher-contracts"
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
