package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/session/openshells"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type shellWatch struct {
	store *state.State
	open  openshells.Shells
}

func newShellWatch(store *state.State) *shellWatch {
	watch := &shellWatch{store: store}
	if store != nil {
		store.OnSessionRenamed(watch.open.Rename)
		store.OnSessionRemoved(watch.open.Forget)
	}
	return watch
}

func (w *shellWatch) tap(incarnation string, publish func(contracts.Event)) func(contracts.Event) {
	return func(event contracts.Event) {
		if openshells.Follows(event) {
			w.follow(incarnation, event)
		}
		publish(event)
	}
}

func (w *shellWatch) follow(incarnation string, event contracts.Event) {
	var name string
	present := w.store.WhileSessionPresent(incarnation, func(current string) {
		name = current
		w.open.Observe(current, event)
	})
	if present {
		w.syncCheck(name)
	}
}

func (w *shellWatch) syncCheck(session string) {
	check, ok := w.open.Check(session)
	if !ok {
		w.store.ClearCheckRun(session)
		return
	}
	w.store.SetCheckRun(session, localreview.Check{Command: check.Command, State: string(check.State)})
}

func (w *shellWatch) interrupted(session string) string {
	command := w.open.Take(session)
	w.store.ClearCheckRun(session)
	return command
}
