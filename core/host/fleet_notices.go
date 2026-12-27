package host

import (
	"context"
	"errors"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

type fleetWatch interface {
	Run(ctx context.Context)
}

func startFleetWatches(ctx context.Context, watches ...fleetWatch) func() {
	watchCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	for _, watch := range watches {
		running.Go(func() { watch.Run(watchCtx) })
	}
	return func() {
		stop()
		running.Wait()
	}
}

func (n *sessionNotices) fleet(notice contracts.Notice) {
	n.emit("", contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

func newSkillWatch(memories memorylink.Source, notices *sessionNotices) *skilllibrary.Watch {
	return skilllibrary.NewWatch(skilllibrary.WatchNeeds{
		Lend:     memorylink.Lend(memories),
		NoMemory: func(err error) bool { return errors.Is(err, memorylink.ErrNoPlugin) },
		Announce: notices.fleet,
	})
}
