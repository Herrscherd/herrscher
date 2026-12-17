package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

var (
	errMissingKey = errors.New("cli: mounted command without a declared help key")
	errUntextKey  = errors.New("cli: mounted command key without text")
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
// matched. A mounted command the tree cannot parse yields a typed error, never an empty Input.
func (x CommandIndex) Resolve(args []string) ([]string, contracts.Input, bool, error) {
	if facts, rest, ok := x.mountedLeaf(args); ok {
		path := facts.Path
		if len(rest) > 0 {
			return path, contracts.Input{}, true, usageFailure(x.reg.messages, errTreeArguments, clitext.Params{clitext.ParamName: strconv.Quote(strings.Join(path, " "))})
		}
		return path, contracts.Input{}, true, x.reg.missingRequired(path, facts.Params, nil)
	}
	path, input, ok := x.reg.resolve(args)
	return path, input, ok, nil
}

// Mounted reports the facts of the mounted leaf at exactly path, and whether there is one.
func (x CommandIndex) Mounted(path []string) (contracts.Facts, bool) {
	facts, rest, ok := x.mountedLeaf(path)
	if !ok || len(rest) > 0 {
		return contracts.Facts{}, false
	}
	return facts, true
}

func (x CommandIndex) mountedLeaf(args []string) (contracts.Facts, []string, bool) {
	leaf, rest, ok := x.reg.tree.Lookup(args)
	if !ok {
		return contracts.Facts{}, nil, false
	}
	return leaf.Facts(), rest, true
}

// Check refuses, at startup, a mounted command whose path starts with a path listed by authz, exact or as a family
// prefix, and a mounted command whose help key or parameter key is not declared, or has no text in a language of the
// catalog.
func (x CommandIndex) Check(legacy [][]string) error {
	for _, spec := range x.reg.tree.Specs() {
		name := strings.Join(spec.Path, " ")
		for _, listed := range legacy {
			if len(listed) <= len(spec.Path) && slices.Equal(spec.Path[:len(listed)], listed) {
				return fmt.Errorf("%w %q", errDuplicateCommand, name)
			}
		}
		if err := checkKeyText(spec.Help); err != nil {
			return fmt.Errorf("command %q: %w", name, err)
		}
		for _, param := range spec.Params {
			if err := checkKeyText(param.Help); err != nil {
				return fmt.Errorf("command %q, param %s: %w", name, param.Name, err)
			}
		}
	}
	return nil
}

func checkKeyText(raw string) error {
	if raw == "" {
		return errMissingKey
	}
	key, err := clitext.DeclaredKey(raw)
	if err != nil {
		return err
	}
	missing, err := clitext.UntextedLanguages(key)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w %q in %v", errUntextKey, raw, missing)
	}
	return nil
}
