package host

import (
	"context"
	"errors"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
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

func newSkillWatch(memories memorylink.Source, notices *noticefeed.Feed) *skilllibrary.Watch {
	return skilllibrary.NewWatch(skilllibrary.WatchNeeds{
		Lend:     memorylink.Lend(memories),
		NoMemory: func(err error) bool { return errors.Is(err, memorylink.ErrNoPlugin) },
		Announce: notices.Fleet,
	})
}
