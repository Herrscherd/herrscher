package cli

import (
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// FamilyLeaves returns the mounted leaves of a family, in the order the tree declares them.
func (x CommandIndex) FamilyLeaves(family string) []contracts.Facts {
	var leaves []contracts.Facts
	for _, spec := range x.reg.tree.Specs() {
		if len(spec.Path) < 2 || spec.Path[0] != family {
			continue
		}
		if facts, ok := x.Mounted(spec.Path); ok {
			leaves = append(leaves, facts)
		}
	}
	return leaves
}

// FamilyUsage renders the synopsis of a family and one line per mounted leaf, each with its registered help. It reports
// false when the family has no mounted leaf.
func (r *Registry) FamilyUsage(lang i18n.Language, family string) (string, bool, error) {
	leaves := r.Index().FamilyLeaves(family)
	if len(leaves) == 0 {
		return "", false, nil
	}
	translator := r.messages.For(lang)
	names := make([]string, 0, len(leaves))
	width := 0
	for index := range leaves {
		name := leaves[index].Path[len(leaves[index].Path)-1]
		names = append(names, name)
		width = max(width, len(name))
	}
	var out strings.Builder
	if _, err := fmt.Fprintf(&out, "%s <%s>\n", family, strings.Join(names, "|")); err != nil {
		return "", true, err
	}
	for index := range leaves {
		help, err := r.helpText(translator, leaves[index].Path, leaves[index].Help)
		if err != nil {
			return "", true, err
		}
		if _, err := fmt.Fprintf(&out, "  %-*s  %s\n", width, names[index], help); err != nil {
			return "", true, err
		}
	}
	return out.String(), true, nil
}
