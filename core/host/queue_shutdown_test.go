package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func abandonedTexts(events []contracts.Event) []string {
	var texts []string
	for idx := range events {
		if events[idx].T == eventwire.EventAbandoned {
			texts = append(texts, events[idx].Text)
		}
	}
	return texts
}
