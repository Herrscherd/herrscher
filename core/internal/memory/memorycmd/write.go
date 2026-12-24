package memorycmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

func (c commands) forget(ctx context.Context, held contracts.Memory, input contracts.Input) (contracts.Result, error) {
	deleter, ok := held.(contracts.Deleter)
	if !ok {
		return contracts.Result{}, ErrForgetUnsupported
	}
	key := input.Get(paramKey)
	if err := deleter.Delete(ctx, key); err != nil {
		return contracts.Result{}, err
	}
	forgottenAt := c.Now()
	err := c.Ledger.Change(ctx, func(counts *memory.Counts) { counts.Forget(key, forgottenAt) })
	if err != nil {
		c.Log.Error("memory forgotten but its recall count not cleared", "key", key, "err", err)
		return contracts.Result{}, ErrRecallsNotCleared
	}
	return c.said(clitext.HostMemoryForgotten, clitext.Params{clitext.ParamKey: key}), nil
}

func (c commands) record(ctx context.Context, held contracts.Memory, input contracts.Input) (contracts.Result, error) {
	kind := contracts.NodeKind(input.Get(paramKind))
	if !memory.IsKind(kind) {
		return contracts.Result{}, c.unknownKind(input.Get(paramKind))
	}
	key := input.Get(paramKey)
	if err := held.Record(ctx, contracts.Node{Key: key, Kind: kind, Title: input.Get(paramTitle), Body: input.Get(paramBody)}); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostMemoryRecorded, clitext.Params{clitext.ParamKey: key}), nil
}

func (c commands) unlink(ctx context.Context, held contracts.Memory, input contracts.Input) (contracts.Result, error) {
	source, target := input.Get(paramFrom), input.Get(paramTo)
	if err := held.Unlink(ctx, source, target); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostMemoryUnlinked, clitext.Params{clitext.ParamFrom: source, clitext.ParamTo: target}), nil
}
