package skillcmd

import (
	"context"
	"errors"
	"io/fs"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	hostmemory "github.com/Herrscherd/herrscher/core/internal/memory"
)

type skillBody struct {
	Body string `json:"body"`
}

func (c commands) read(ctx context.Context, input command.Input) (contracts.Result, error) {
	key := input.Get(paramKey)
	return c.Lend(ctx, func(held memory.Memory) (contracts.Result, error) {
		subgraph, err := held.Recall(ctx, key, 0)
		if errors.Is(err, fs.ErrNotExist) {
			return contracts.Result{}, hostmemory.ErrNoMemory
		}
		if err != nil {
			return contracts.Result{}, err
		}
		if subgraph.Root.Kind != memory.KindSkill {
			return contracts.Result{}, c.failure(nil, clitext.HostFaultSkillReadNotSkill, clitext.Params{clitext.ParamKey: key})
		}
		body := skillBody{Body: subgraph.Root.Body}
		return cli.Rendered(body, func(*clitext.Messages, i18n.Language) (string, error) {
			return body.Body, nil
		}), nil
	})
}
