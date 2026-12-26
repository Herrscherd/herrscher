package host

import (
	"context"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type memorySource interface {
	borrow(ctx context.Context) (contracts.Memory, io.Closer, error)
	explain(cause error) error
}

func (options Options) memorySource(messages *clitext.Messages) memorySource {
	switch {
	case options.sessionSocket != "":
		return daemonOnlyMemory{socket: options.sessionSocket}
	case options.RemoteMemory != nil:
		return options.RemoteMemory
	}
	return localMemory{messages: messages}
}

func (options Options) releaseRemoteMemory() {
	if options.RemoteMemory != nil {
		obs.CloseRead(options.RemoteMemory)
	}
}

type localMemory struct {
	messages *clitext.Messages
}

func (l localMemory) borrow(ctx context.Context) (contracts.Memory, io.Closer, error) {
	mem, err := buildFirstMemory(ctx, l.messages)
	if err != nil {
		return nil, nil, err
	}
	return mem, mem, nil
}

func (localMemory) explain(cause error) error { return cause }

type daemonOnlyMemory struct {
	socket string
}

func (d daemonOnlyMemory) borrow(context.Context) (contracts.Memory, io.Closer, error) {
	return nil, nil, &daemonlink.NotRunningError{Socket: d.socket}
}

func (daemonOnlyMemory) explain(cause error) error { return cause }

func lendMemory(source memorySource) contracts.MemoryLender {
	return func(ctx context.Context, use func(contracts.Memory) (contracts.Result, error)) (contracts.Result, error) {
		mem, release, err := source.borrow(ctx)
		if err != nil {
			return contracts.Result{}, err
		}
		defer obs.CloseRead(release)
		result, err := use(mem)
		return result, source.explain(err)
	}
}
