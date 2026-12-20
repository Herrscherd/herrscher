package cli

import (
	"fmt"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// CommandIndex is the one resolver of the host: it reads the mounted tree, then the registry.
type CommandIndex struct {
	reg *Registry
}

// Index returns the resolver of the registry.
func (r *Registry) Index() CommandIndex {
	return CommandIndex{reg: r}
}

// Resolve reports the command path args address, the Input parsed for it and whether a command matched. The tree and the
// registry are read by one lookup, so a mounted leaf and a registered command parse their arguments the same way.
func (x CommandIndex) Resolve(args []string) ([]string, contracts.Input, bool) {
	return x.reg.resolve(args)
}

// Verbs lists every command the host knows, once each: the mounted leaves, the natives and the paths authz still lists.
// A family an authz list names is dropped when a command of that family is listed too.
func (x CommandIndex) Verbs() []authz.Verb {
	var verbs []authz.Verb
	seen := make(map[string]bool)
	add := func(path []string) {
		key := strings.Join(path, " ")
		if seen[key] {
			return
		}
		seen[key] = true
		verbs = append(verbs, x.Verb(path))
	}
	for _, spec := range x.reg.tree.Specs() {
		add(spec.Path)
	}
	for i := range x.reg.cmds {
		add(x.reg.cmds[i].Path)
	}
	for _, path := range authz.LegacyPaths() {
		add(path)
	}
	return withoutExtendedFamilies(verbs, authz.LegacyFamilies())
}

// Verb reports the facts of the command at path: those of its mounted leaf when the tree holds one, otherwise those of the
// native registry. Every listing and every decision reads a command's facts through here.
func (x CommandIndex) Verb(path []string) authz.Verb {
	if facts, ok := x.Mounted(path); ok {
		return authz.Verb{Path: path, Contributed: facts.Contributed, ReadOnly: facts.Effect == contracts.EffectRead, Access: mountedAccess(facts), Rule: mountedRule(facts)}
	}
	return authz.Verb{Path: path, Contributed: x.reg.Contributed(path), ReadOnly: x.reg.ReadOnly(path), Access: x.reg.AccessOf(path)}
}

func mountedRule(facts contracts.Facts) authz.Rule {
	return authz.Rule{Mounted: true, Role: facts.Role, Sessions: facts.Sessions, Stewards: facts.Stewards, Level: facts.Effect.Level(), Self: facts.Self}
}

func withoutExtendedFamilies(verbs []authz.Verb, families [][]string) []authz.Verb {
	var kept []authz.Verb
	for _, verb := range verbs {
		if !isExtendedFamily(verb.Path, verbs, families) {
			kept = append(kept, verb)
		}
	}
	return kept
}

func isExtendedFamily(path []string, verbs []authz.Verb, families [][]string) bool {
	if !slices.ContainsFunc(families, func(family []string) bool { return slices.Equal(family, path) }) {
		return false
	}
	return slices.ContainsFunc(verbs, func(other authz.Verb) bool { return strictPrefix(path, other.Path) })
}

// OpenFamilies returns the first word of every mounted family whose commands declare it open to plugins.
func (x CommandIndex) OpenFamilies() map[string]bool {
	open := make(map[string]bool)
	for _, spec := range x.reg.tree.Specs() {
		if facts, ok := x.Mounted(spec.Path); ok && len(spec.Path) > 1 && facts.Plugins {
			open[spec.Path[0]] = true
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

// Check refuses, at startup, a mounted command that a listed authz path claims, and a mounted command or parameter whose
// help key has no text in a language of texts.
func (x CommandIndex) Check(legacy [][]string, texts clitext.HostTexts) error {
	if err := x.checkLegacy(legacy); err != nil {
		return err
	}
	return x.checkKeys(texts)
}

func (x CommandIndex) checkLegacy(legacy [][]string) error {
	for _, spec := range x.reg.tree.Specs() {
		for _, listed := range legacy {
			if slices.Equal(listed, spec.Path) || strictPrefix(listed, spec.Path) {
				return fmt.Errorf("%w %q", errDuplicateCommand, strings.Join(spec.Path, " "))
			}
		}
	}
	return nil
}

func (x CommandIndex) checkKeys(texts clitext.HostTexts) error {
	for _, spec := range x.reg.tree.Specs() {
		name := strings.Join(spec.Path, " ")
		if err := checkUntexted(texts, clitext.CommandHelpKey(spec.Path)); err != nil {
			return fmt.Errorf("%q %w", name, err)
		}
		for _, param := range spec.Params {
			if err := checkKeyText(texts, param.Help); err != nil {
				return fmt.Errorf("%q %q %w", name, param.Name, err)
			}
		}
	}
	return nil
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
