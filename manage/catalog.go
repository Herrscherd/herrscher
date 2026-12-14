package manage

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
)

var (
	errUnknownPlugin   = clitext.NewSentinel(clitext.ManageErrUnknownPlugin, "unknown plugin")
	errAmbiguousPlugin = clitext.NewSentinel(clitext.ManageErrAmbiguousPlugin, "ambiguous plugin")
	errRemoveVersion   = clitext.NewSentinel(clitext.ManageErrRemoveVersion, "remove takes no version")
)

func editTarget(messages *clitext.Messages, catalog setupModules, sub, arg string) (string, string, error) {
	module, version, err := resolveModule(messages, catalog, arg)
	if err != nil {
		return "", "", err
	}
	if sub == verbRemove && version != "" {
		return "", "", failure(messages, errRemoveVersion, clitext.ManagePluginEditUsage, clitext.Params{clitext.ParamVerb: sub})
	}
	return module, version, nil
}

func resolveModule(messages *clitext.Messages, catalog setupModules, arg string) (string, string, error) {
	name, version := splitModuleVersion(arg)
	if isModulePath(name) || catalog.at(name) != nil {
		return name, version, nil
	}
	if category, kind, ok := strings.Cut(name, "/"); ok {
		if mod := catalog.find(category, kind); mod != nil {
			return mod.Path, version, nil
		}
		if slices.Contains(categories(), category) {
			return "", "", failure(messages, errUnknownPlugin, clitext.ManagePluginUnknown, clitext.Params{clitext.ParamName: name})
		}
		return name, version, nil
	}
	matches := catalog.keep(func(mod *setupModule) bool { return mod.Kind == name })
	switch len(matches) {
	case 0:
		return "", "", failure(messages, errUnknownPlugin, clitext.ManagePluginUnknown, clitext.Params{clitext.ParamName: name})
	case 1:
		return matches[0].Path, version, nil
	default:
		return "", "", failure(messages, errAmbiguousPlugin, clitext.ManagePluginAmbiguous, clitext.Params{
			clitext.ParamName:    name,
			clitext.ParamChoices: strings.Join(choiceNames(matches), ", "),
		})
	}
}

func isModulePath(name string) bool {
	segments := strings.Split(name, "/")
	return strings.Contains(segments[0], ".") || len(segments) > 2
}

func choiceNames(mods setupModules) []string {
	names := make([]string, 0, len(mods))
	for _, mod := range mods {
		names = append(names, mod.Category+"/"+mod.Kind)
	}
	return names
}

func writeModuleCatalog(messages *clitext.Messages, out io.Writer, mods setupModules) error {
	for _, mod := range mods {
		if _, err := fmt.Fprintf(out, "%s/%s  %s  %s\n", mod.Category, mod.Kind, mod.Path, catalogState(messages, mod)); err != nil {
			return err
		}
	}
	return nil
}

func catalogState(messages *clitext.Messages, mod *setupModule) string {
	if mod.compiledIn() {
		return msg(messages, clitext.ManageCatalogCompiled, nil)
	}
	return msg(messages, clitext.ManageCatalogNotCompiled, nil)
}
