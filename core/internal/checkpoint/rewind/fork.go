package rewind

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const forkSuffix = "-fork"

// Fork creates a session at the checkpoint of name at position, files and conversation, and returns the name it bears:
// alias, or one made from name when alias is empty. The source is left as it is, and a fork that cannot be brought to the
// checkpoint is discarded.
func (d *Desk) Fork(ctx context.Context, name string, position int, alias string) (string, error) {
	daemon, running := d.needs.Daemon(ctx)
	if !running {
		return "", ErrForkNeedsDaemon
	}
	source, err := d.checkpointed(name)
	if err != nil {
		return "", err
	}
	entry, err := d.needs.Store.Get(ctx, source.Worktree, source.Key, position)
	if err != nil {
		return "", err
	}
	if !holdsConversation(entry) {
		return "", ErrConversationFork
	}
	base, err := checkpoint.Head(ctx, source.Worktree)
	if err != nil {
		return "", err
	}
	if alias == "" {
		alias = source.Name + forkSuffix
	}
	if err := daemon.Fork(ctx, source.Name, alias, base); err != nil {
		return "", d.needs.Messages.CausedFailure(i18n.English, err, clitext.ForkFailed, clitext.Params{clitext.ParamName: source.Name})
	}
	if err := d.bringTo(ctx, daemon, alias, source, entry); err != nil {
		obs.LogCleanup(daemon.Discard(context.WithoutCancel(ctx), alias))
		return "", err
	}
	return alias, nil
}

func (d *Desk) bringTo(ctx context.Context, daemon Daemon, name string, source Session, entry checkpoint.Entry) error {
	fork, err := d.needs.Find(name)
	if err != nil || fork.Worktree == "" {
		return d.needs.Messages.CausedFailure(i18n.English, ErrForkNoWorktree, clitext.ForkFailed, clitext.Params{clitext.ParamName: name})
	}
	if err := d.needs.Store.Materialize(ctx, fork.Worktree, entry.Commit); err != nil {
		return d.needs.Messages.CausedFailure(i18n.English, err, clitext.ForkCheckpointNotApplied, clitext.Params{clitext.ParamName: name, clitext.ParamPosition: entry.Index})
	}
	token, err := d.carry(source, entry, fork.Dir)
	if err != nil {
		return d.needs.Messages.CausedFailure(i18n.English, err, clitext.ForkNotTaken, clitext.Params{clitext.ParamName: name, clitext.ParamPosition: entry.Index})
	}
	if token == "" {
		return nil
	}
	if err := daemon.Resume(name, token); err != nil {
		return d.needs.Messages.CausedFailure(i18n.English, err, clitext.ForkNotResumed, clitext.Params{clitext.ParamName: name})
	}
	return nil
}
