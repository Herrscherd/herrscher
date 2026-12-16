package cli

import (
	"errors"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrIndexCollision reports a path that is both mounted in the tree and listed by authz.
var ErrIndexCollision = errors.New("cli: a command is both mounted in the tree and listed by authz")

// CommandIndex is the one resolver of the host: it reads the mounted tree, then the registry.
type CommandIndex struct {
	reg *Registry
}

// Index returns the resolver of the registry.
func (r *Registry) Index() CommandIndex {
	return CommandIndex{reg: r}
}

// Mount inserts a family or a leaf in the tree under root.
func (r *Registry) Mount(root contracts.Root, node contracts.TreeNode) error {
	return r.tree.Insert(root, node)
}

// Resolve reports the command path args address and the Input parsed for it, as Registry.Resolve does.
func (x CommandIndex) Resolve(args []string) ([]string, contracts.Input, bool) {
	if leaf, _, ok := x.reg.tree.Lookup(args); ok {
		return leaf.Facts().Path, contracts.Input{}, true
	}
	return x.reg.Resolve(args)
}

// Check refuses a path that is both mounted in the tree and listed by authz.
func (x CommandIndex) Check(legacy [][]string) error {
	listed := make(map[string]bool, len(legacy))
	for _, path := range legacy {
		listed[strings.Join(path, " ")] = true
	}
	for _, spec := range x.reg.tree.Specs() {
		if verb := strings.Join(spec.Path, " "); listed[verb] {
			return fmt.Errorf("%w %q", ErrIndexCollision, verb)
		}
	}
	return nil
}
