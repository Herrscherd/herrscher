package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func abandonedTexts(events []contracts.Event) []string {
	var texts []string
	for idx := range events {
		if events[idx].Body.Type() == contracts.EventAbandoned {
			texts = append(texts, events[idx].Text)
		}
	}
	return texts
}
