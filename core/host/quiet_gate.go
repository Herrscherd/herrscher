package host

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func quietGateOf(store *state.State, now func() time.Time, after func(time.Duration, func())) quiet.Gate {
	return quiet.New(quiet.Needs{Hours: func() quiet.Hours { return store.Notifications().Quiet }, Now: now, After: after})
}

func runAfter(delay time.Duration, run func()) {
	time.AfterFunc(delay, run)
}
