// Package ui holds what the app draws: the interfaces the installed plugins declare, the small apps a person adds, and the profile the app keeps for each person.
package ui

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher-contracts/ui"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Installed is what the interfaces are checked against: the installed plugins, and the commands an interface may name.
type Installed struct {
	plugins func() []plugin.Plugin
	verbs   func() []contracts.UIVerb
}

// NewInstalled returns what the daemon installs: its plugins, the command families of the connectors it hosts, and every command it mounts. The commands are read once, at the first question, when everything is mounted.
func NewInstalled(plugins func() []plugin.Plugin, connectors func() []string, commands func() []command.Facts) Installed {
	return Installed{plugins: plugins, verbs: sync.OnceValue(func() []contracts.UIVerb {
		return verbsOf(commands(), connectors(), plugins())
	})}
}

// Rejected is the interface of a plugin the daemon does not serve, and why.
type Rejected struct {
	Kind string
	Code contracts.Code
}

type drawn struct {
	plugin *plugin.Plugin
	bundle ui.Bundle
}

// Interfaces answers what the app draws for a caller. The interfaces of the plugins are checked once, those of the caller follow what it adds.
type Interfaces struct {
	log           *slog.Logger
	apps          *Apps
	checked       func() ([]drawn, []Rejected)
	contributions func() protocol.UIContributions
	catalogs      *catalogs
}

// NewInterfaces returns the interfaces of the installed plugins, followed by the apps of whoever asks.
func NewInterfaces(installed Installed, apps *Apps, log *slog.Logger) *Interfaces {
	checked := sync.OnceValues(func() ([]drawn, []Rejected) {
		return checkInterfaces(installed.verbs(), installed.plugins(), log)
	})
	kept := func() []drawn {
		served, _ := checked()
		return served
	}
	return &Interfaces{
		log:           log,
		apps:          apps,
		checked:       checked,
		contributions: sync.OnceValue(func() protocol.UIContributions { return bundlesOf(kept()) }),
		catalogs:      newCatalogs(func(lang i18n.Language) protocol.UICatalog { return catalogOf(kept(), lang, log) }),
	}
}

// Contributions returns what the app draws for the caller.
func (i *Interfaces) Contributions(ctx context.Context) protocol.UIContributions {
	return slices.Concat(i.contributions(), bundlesOf(i.appsOf(ctx)))
}

// Catalog returns the texts of these interfaces in lang.
func (i *Interfaces) Catalog(ctx context.Context, lang i18n.Language) protocol.UICatalog {
	return slices.Concat(i.catalogs.of(lang), catalogOf(i.appsOf(ctx), lang, i.log))
}

// Rejected returns the plugins whose interface is left out.
func (i *Interfaces) Rejected() []Rejected {
	_, rejected := i.checked()
	return rejected
}

func (i *Interfaces) appsOf(ctx context.Context) []drawn {
	if authz.PrincipalFrom(ctx).Session != "" {
		return nil
	}
	return i.apps.served(ctx)
}

func checkInterfaces(verbs []contracts.UIVerb, plugins []plugin.Plugin, log *slog.Logger) ([]drawn, []Rejected) {
	kept := []drawn{}
	var rejected []Rejected
	for index := range plugins {
		declared := &plugins[index]
		if declared.UI == nil {
			continue
		}
		err := checkCatalog(declared.Catalog)
		var bundle ui.Bundle
		if err == nil {
			bundle, err = plugin.LoadUI(declared)
		}
		if err == nil {
			err = bundle.CheckVerbs(verbs)
		}
		if err != nil {
			log.Warn("plugin interface left out", "plugin", declared.Manifest.Kind, "err", err)
			rejected = append(rejected, Rejected{Kind: declared.Manifest.Kind, Code: rejectionCode(err)})
			continue
		}
		kept = append(kept, drawn{plugin: declared, bundle: bundle})
	}
	return kept, rejected
}

func rejectionCode(err error) contracts.Code {
	switch {
	case errors.Is(err, ui.ErrIcon), errors.Is(err, ui.ErrIconFile):
		return contracts.CodeHealthInterfaceIcon
	case errors.Is(err, ui.ErrText):
		return contracts.CodeHealthInterfaceText
	case errors.Is(err, ErrCatalog):
		return contracts.CodeHealthInterfaceCatalog
	case errors.Is(err, ui.ErrVerb), errors.Is(err, ui.ErrWrite), errors.Is(err, ui.ErrReach):
		return contracts.CodeHealthInterfaceVerb
	}
	return contracts.CodeHealthInterfaceDeclaration
}

func bundlesOf(served []drawn) protocol.UIContributions {
	bundles := protocol.UIContributions{}
	for index := range served {
		bundles = append(bundles, served[index].bundle)
	}
	return bundles
}
