package cli

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	singleWordPathLen = 1
	subcommandPathLen = 2
	maxPathLen        = 3
)

// Tree returns the leaves of the command tree the registered commands form, each with the role, agents answer, reach and reads it resolves to. A command of a single word has no place in the tree of the contract and is left out.
func (r *Registry) Tree() ([]contracts.Leaf, error) {
	return r.tree(r.cmds)
}

func (r *Registry) tree(cmds []contracts.Cmd) ([]contracts.Leaf, error) {
	families := make(map[string]*contracts.Definition)
	branches := make(map[string]*contracts.Definition)
	var roots []*contracts.Definition
	for index := range cmds {
		cmd := cmds[index]
		if len(cmd.Path) == singleWordPathLen {
			continue
		}
		if len(cmd.Path) > maxPathLen {
			return nil, &contracts.NodeError{Path: cmd.Path, Err: contracts.ErrDepth}
		}
		family, ok := families[cmd.Path[0]]
		if !ok {
			family = contracts.Family(cmd.Path[0])
			families[cmd.Path[0]] = family
			roots = append(roots, family)
		}
		r.place(family, branches, cmd)
	}
	return contracts.Build(roots...)
}

func (r *Registry) place(family *contracts.Definition, branches map[string]*contracts.Definition, cmd contracts.Cmd) {
	if len(cmd.Path) == subcommandPathLen {
		family.Commands(r.leaf(contracts.Command(cmd.Path[1]), cmd))
		return
	}
	branchKey := key(cmd.Path[:2])
	branch, ok := branches[branchKey]
	if !ok {
		branch = contracts.Command(cmd.Path[1])
		branches[branchKey] = branch
		family.Commands(branch)
	}
	branch.Subcommands(r.leaf(contracts.Sub(cmd.Path[2]), cmd))
}

func (r *Registry) leaf(node *contracts.Definition, cmd contracts.Cmd) *contracts.Definition {
	role, agents := authz.Derive(cmd.Path, r.Contributed(cmd.Path))
	node.Help(cmd.Help).Role(role).Agents(agents).Reach(contracts.ReachOf(cmd.UIReach))
	if cmd.ReadOnly {
		node.Reads()
	}
	if cmd.Access.Valid() {
		node.Access(cmd.Access.Resource, cmd.Access.Level)
	}
	for _, param := range cmd.Params {
		if param.ValueRequired {
			node.ValueParam(param.Name, param.Help, param.Required)
		} else {
			node.Param(param.Name, param.Help, param.Required)
		}
	}
	return node.Run(cmd.Run)
}
