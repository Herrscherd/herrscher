package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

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

// Resolve reports the command path args address, the Input parsed for it and whether a command
// matched. A mounted command whose arguments follow its path yields errTreeArguments with the path
// and an empty Input: the tree cannot parse them yet, so no decision reads an empty Input for them.
// A mounted command given no arguments yields an empty Input, which is its parse. A registry command
// keeps Registry's rule: a parse failure yields the path and an empty Input, and no error.
func (x CommandIndex) Resolve(args []string) ([]string, contracts.Input, bool, error) {
	if leaf, rest, ok := x.reg.tree.Lookup(args); ok {
		path := leaf.Facts().Path
		if len(rest) > 0 {
			return path, contracts.Input{}, true, usageFailure(x.reg.messages, errTreeArguments, clitext.Params{clitext.ParamName: strconv.Quote(strings.Join(path, " "))})
		}
		return path, contracts.Input{}, true, nil
	}
	path, input, ok := x.reg.resolve(args)
	return path, input, ok, nil
}

// Check refuses a mounted command whose path starts with a path listed by authz, exact or as a family prefix.
func (x CommandIndex) Check(legacy [][]string) error {
	for _, spec := range x.reg.tree.Specs() {
		for _, listed := range legacy {
			if len(listed) <= len(spec.Path) && slices.Equal(spec.Path[:len(listed)], listed) {
				return fmt.Errorf("%w %q", errDuplicateCommand, strings.Join(spec.Path, " "))
			}
		}
	}
	return nil
}
