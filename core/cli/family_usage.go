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
	mounted := x.Leaves()
	for index := range mounted {
		if len(mounted[index].Path) > 1 && mounted[index].Path[0] == family {
			leaves = append(leaves, mounted[index])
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
		help, err := r.commandHelpText(translator, leaves[index].Path, leaves[index].Help)
		if err != nil {
			return "", true, err
		}
		if _, err := fmt.Fprintf(&out, "  %-*s  %s\n", width, names[index], help); err != nil {
			return "", true, err
		}
	}
	return out.String(), true, nil
}
