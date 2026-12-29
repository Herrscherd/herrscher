package memorycmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

func (c commands) forget(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	key := input.Get(paramKey)
	if err := c.Shelf.Forget(ctx, held, key); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostMemoryForgotten, clitext.Params{clitext.ParamKey: key}), nil
}

func (c commands) record(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	key, kind := input.Get(paramKey), input.Get(paramKind)
	err := c.Shelf.Record(ctx, held, contractsmemory.Node{Key: key, Kind: contractsmemory.NodeKind(kind), Title: input.Get(paramTitle), Body: input.Get(paramBody)})
	if errors.Is(err, memory.ErrUnknownKind) {
		return contracts.Result{}, c.unknownKind(kind)
	}
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostMemoryRecorded, clitext.Params{clitext.ParamKey: key}), nil
}

func (c commands) unlink(ctx context.Context, held contractsmemory.Memory, input command.Input) (contracts.Result, error) {
	source, target := input.Get(paramFrom), input.Get(paramTo)
	if err := held.Unlink(ctx, source, target); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostMemoryUnlinked, clitext.Params{clitext.ParamFrom: source, clitext.ParamTo: target}), nil
}
