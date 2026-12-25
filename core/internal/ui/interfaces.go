// Package ui holds what the app draws: the interfaces the installed plugins declare, the small apps a person adds, and the profile the app keeps for each person.
package ui

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Installed is what the interfaces are checked against. Connectors names the command families of the connectors the daemon hosts, and Commands every command it mounts: both are read at the first question, once everything is mounted.
type Installed struct {
	Plugins    func() []contracts.Plugin
	Connectors func() []string
	Commands   func() []contracts.Facts
}

func (i Installed) verbs() func() []contracts.UIVerb {
	return sync.OnceValue(func() []contracts.UIVerb {
		return verbsOf(i.Commands(), i.Connectors(), i.Plugins())
	})
}

// Rejected is the interface of a plugin the daemon does not serve, and why.
type Rejected struct {
	Kind string
	Code contracts.Code
}

type drawn struct {
	plugin *contracts.Plugin
	bundle contracts.UIBundle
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
	verbs := installed.verbs()
	checked := sync.OnceValues(func() ([]drawn, []Rejected) {
		return checkInterfaces(verbs(), installed.Plugins(), log)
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

func checkInterfaces(verbs []contracts.UIVerb, plugins []contracts.Plugin, log *slog.Logger) ([]drawn, []Rejected) {
	kept := []drawn{}
	var rejected []Rejected
	for index := range plugins {
		plugin := &plugins[index]
		if plugin.UI == nil {
			continue
		}
		err := checkCatalog(plugin.Catalog)
		var bundle contracts.UIBundle
		if err == nil {
			bundle, err = contracts.LoadUI(plugin)
		}
		if err == nil {
			err = bundle.CheckVerbs(verbs)
		}
		if err != nil {
			log.Warn("plugin interface left out", "plugin", plugin.Manifest.Kind, "err", err)
			rejected = append(rejected, Rejected{Kind: plugin.Manifest.Kind, Code: rejectionCode(err)})
			continue
		}
		kept = append(kept, drawn{plugin: plugin, bundle: bundle})
	}
	return kept, rejected
}

func rejectionCode(err error) contracts.Code {
	switch {
	case errors.Is(err, contracts.ErrUIIcon), errors.Is(err, contracts.ErrUIIconFile):
		return contracts.CodeHealthInterfaceIcon
	case errors.Is(err, contracts.ErrUIText):
		return contracts.CodeHealthInterfaceText
	case errors.Is(err, ErrCatalog):
		return contracts.CodeHealthInterfaceCatalog
	case errors.Is(err, contracts.ErrUIVerb), errors.Is(err, contracts.ErrUIWrite), errors.Is(err, contracts.ErrUIReach):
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
