package authz

import "strings"

// LegacyPaths returns the verb paths still listed by authz, before their family is migrated: an exact
// verb as its path, and a family pattern such as "role *" as its prefix.
func LegacyPaths() [][]string {
	var paths [][]string
	for _, verb := range legacyVerbs() {
		paths = append(paths, strings.Fields(strings.TrimSuffix(verb, " *")))
	}
	return paths
}

// LegacyFamilies returns the prefixes of the family patterns authz still lists, such as "role" for "role *".
func LegacyFamilies() [][]string {
	var families [][]string
	for _, verb := range legacyVerbs() {
		if family, ok := strings.CutSuffix(verb, " *"); ok {
			families = append(families, strings.Fields(family))
		}
	}
	return families
}

func legacyVerbs() []string {
	var verbs []string
	for _, list := range [][]string{
		viewerVerbs(), memberVerbs(), neverForSessions(), stewardAsks(), roleMapVerbs(),
		agentVerbs(), agentDenies(), sessionLifecycleVerbs(), sessionTitleVerbs(),
	} {
		verbs = append(verbs, list...)
	}
	return verbs
}
