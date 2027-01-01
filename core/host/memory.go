package host

import (
	"context"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func (options Options) memorySource(messages *clitext.Messages) memorylink.Source {
	switch {
	case options.sessionSocket != "":
		return memorylink.Refuse(&daemonlink.NotRunningError{Socket: options.sessionSocket})
	case options.RemoteMemory != nil:
		return options.RemoteMemory
	}
	return memorylink.NewLocal(messages)
}

func (options Options) releaseRemoteMemory() {
	if options.RemoteMemory != nil {
		obs.CloseRead(options.RemoteMemory)
	}
}

func (options Options) askedRemoteMemory() func(ctx context.Context) health.RemoteMemory {
	if options.RemoteMemory == nil {
		return nil
	}
	return func(ctx context.Context) health.RemoteMemory {
		return remoteMemoryHealth(options.RemoteMemory.Serving(ctx))
	}
}

func remoteMemoryHealth(serving memorylink.Serving) health.RemoteMemory {
	return health.RemoteMemory{Instance: serving.Instance, Addr: serving.Addr, Reason: (*health.Reason)(serving.Reason)}
}

func openMemoryRecalls(statePath string, log *slog.Logger) *memory.Recalls {
	return memory.New(recallNeeds(recallfile.Beside(statePath), log))
}

func recallNeeds(ledger recallfile.File, log *slog.Logger) memory.Needs {
	return memory.Needs{Ledger: ledger, Now: time.Now, Log: log.With("path", ledger.Path())}
}
