package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbWatch  = "watch"
	verbAttach = "attach"
)

func sessionWatchNode(messages *hostMessages, store *state.State, journal *eventJournal) (contracts.LeafNode, error) {
	var failures []error
	leaf := watchLeaf(cli.TreeName(verbWatch, &failures), sessionWatchRun(messages, store, journal)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll)
	if len(failures) > 0 {
		return contracts.LeafNode{}, errors.Join(failures...)
	}
	return leaf, nil
}

func attachNode(messages *hostMessages, store *state.State, journal *eventJournal) (contracts.LeafNode, error) {
	var failures []error
	leaf := watchLeaf(cli.TreeName(verbAttach, &failures), sessionWatchRun(messages, store, journal)).Role(contracts.RoleOperator)
	if len(failures) > 0 {
		return contracts.LeafNode{}, errors.Join(failures...)
	}
	return leaf, nil
}
