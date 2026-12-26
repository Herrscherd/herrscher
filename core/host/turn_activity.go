package host

import (
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/timeline"
)

type activityLine struct {
	mu   sync.Mutex
	text string
}

func (a *activityLine) reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.text = ""
}

func (a *activityLine) note(event contracts.Event) {
	if event.T != eventwire.EventThinking && event.T != eventwire.EventStatus {
		return
	}
	text := timeline.BoundField(strings.TrimSpace(event.Text))
	if text == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.text = text
}

func (a *activityLine) current() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.text
}

func (t *sessionTable) ActivityOf(name string) (string, bool) {
	driver := t.lookup(name)
	if driver == nil {
		return "", false
	}
	if _, running := driver.TurnStartedAt(); !running {
		return "", false
	}
	text := driver.activity.current()
	return text, text != ""
}
