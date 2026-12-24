package cli

import (
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// CommandIndex is the one resolver of the host: it reads the mounted tree.
type CommandIndex struct {
	reg *Registry
}

// Index returns the resolver of the registry.
func (r *Registry) Index() CommandIndex {
	return CommandIndex{reg: r}
}

// Resolve reports the command path args address, the Input parsed for it and whether a command matched.
func (x CommandIndex) Resolve(args []string) ([]string, contracts.Input, bool) {
	return x.reg.resolve(args)
}

// Rejects reports whether args address a command and carry a flag that command does not accept.
func (x CommandIndex) Rejects(args []string) bool {
	return x.reg.rejects(args)
}

// Leaves returns the facts of every mounted leaf, in the order the tree declares them.
func (x CommandIndex) Leaves() []contracts.Facts {
	specs := x.reg.tree.Specs()
	leaves := make([]contracts.Facts, 0, len(specs))
	for index := range specs {
		if facts, ok := x.Mounted(specs[index].Path); ok {
			leaves = append(leaves, facts)
		}
	}
	return leaves
}

// Verbs lists the verb of every mounted leaf, once each.
func (x CommandIndex) Verbs() []authz.Verb {
	leaves := x.Leaves()
	verbs := make([]authz.Verb, 0, len(leaves))
	for index := range leaves {
		verbs = append(verbs, verbOf(leaves[index]))
	}
	return verbs
}

// Verb reports the verb of the leaf mounted at path, and a verb nobody runs when there is none.
func (x CommandIndex) Verb(path []string) authz.Verb {
	facts, ok := x.Mounted(path)
	if !ok {
		return authz.Verb{Path: path}
	}
	return verbOf(facts)
}

func verbOf(facts contracts.Facts) authz.Verb {
	return authz.Verb{Path: facts.Path, Contributed: facts.Contributed, Rule: mountedRule(facts)}
}

func mountedRule(facts contracts.Facts) authz.Rule {
	return authz.Rule{Role: facts.Role, Sessions: facts.Sessions, Stewards: facts.Stewards, Level: facts.Effect.Level(), Self: facts.Self, Identified: facts.Identified, Lifecycle: facts.Lifecycle, Unnamed: facts.Unnamed, SessionRefusal: facts.SessionRefusal, AcrossPersons: facts.AcrossPersons}
}

// OpenFamilies returns the first word of every mounted family whose commands declare it open to plugins.
func (x CommandIndex) OpenFamilies() map[string]bool {
	open := make(map[string]bool)
	leaves := x.Leaves()
	for index := range leaves {
		if len(leaves[index].Path) > 1 && leaves[index].Plugins {
			open[leaves[index].Path[0]] = true
		}
	}
	return open
}

// HumanDecides reports whether the mounted leaf that args address needs a human for the arguments after it, and whether a
// leaf is mounted there at all.
func (x CommandIndex) HumanDecides(args []string) (bool, bool) {
	facts, rest, ok := x.mountedLeaf(args)
	if !ok {
		return false, false
	}
	return facts.HumanDecides(rest), true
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

// Check refuses, at startup, a mounted command whose help, parameter or refusal key has no text in a language of texts.
func (x CommandIndex) Check(texts clitext.HostTexts) error {
	for _, spec := range x.reg.tree.Specs() {
		if x.reg.Contributed(spec.Path) {
			continue
		}
		if err := x.checkSpecKeys(texts, spec); err != nil {
			return fmt.Errorf("%q %w", strings.Join(spec.Path, " "), err)
		}
	}
	return nil
}

func (x CommandIndex) checkSpecKeys(texts clitext.HostTexts, spec contracts.Spec) error {
	key, err := x.reg.mountedHelpKey(spec.Path, spec.Help)
	if err != nil {
		return err
	}
	if err := x.reg.checkHelpText(texts, spec.Path, key); err != nil {
		return err
	}
	for _, param := range spec.Params {
		if err := x.reg.checkParamText(texts, spec.Path, param.Help); err != nil {
			return fmt.Errorf("%q %w", param.Name, err)
		}
	}
	facts, _ := x.Mounted(spec.Path)
	if facts.SessionRefusal == "" {
		return nil
	}
	return checkKeyText(texts, facts.SessionRefusal)
}

func checkKeyText(texts clitext.HostTexts, raw string) error {
	if raw == "" {
		return errMissingKey
	}
	key, err := clitext.DeclaredKey(raw)
	if err != nil {
		return err
	}
	return checkUntexted(texts, key)
}

func checkUntexted(texts clitext.HostTexts, key clitext.Key) error {
	if missing := texts.Untexted(key); len(missing) > 0 {
		return fmt.Errorf("%w %q %v", errUntextKey, key, missing)
	}
	return nil
}
