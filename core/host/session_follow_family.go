package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbWatch  = "watch"
	verbAttach = "attach"
)

func sessionWatchNode(messages *clitext.Messages, store *state.State, journal *eventjournal.Journal) (contracts.LeafNode, error) {
	var failures []error
	leaf := sessionWatchLeaf(cli.TreeName(verbWatch, &failures), sessionWatchRun(messages, store, journal))
	if len(failures) > 0 {
		return contracts.LeafNode{}, errors.Join(failures...)
	}
	return leaf, nil
}

func sessionWatchLeaf(path contracts.Name, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return watchLeaf(path, run).Role(contracts.RoleViewer).Sessions(contracts.SessionAll)
}

func attachNode(messages *clitext.Messages, store *state.State, journal *eventjournal.Journal) (contracts.LeafNode, error) {
	var failures []error
	leaf := watchLeaf(cli.TreeName(verbAttach, &failures), sessionWatchRun(messages, store, journal)).Role(contracts.RoleOperator)
	if len(failures) > 0 {
		return contracts.LeafNode{}, errors.Join(failures...)
	}
	return leaf, nil
}
