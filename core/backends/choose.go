package backends

import (
	"cmp"
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

// Wish is what a session says of its backend. Every field may be empty.
type Wish struct {
	Vendor string
	Cmd    string
	Model  string
}

// Choice is the backend a session starts on: its plugin, its model when the session names one, and the command to run, empty when the wished one belongs to another backend.
type Choice struct {
	Plugin contracts.Plugin
	Model  modelcatalog.Entry
	Cmd    string
}

// Chooser picks a backend among the installed ones.
type Chooser struct {
	Installed []contracts.Plugin
	Models    *modelcatalog.Discovery
}

// Preferred names the backend the operator chose for the sessions that name none.
func Preferred() string {
	return envx.Getenv(envx.BackendVar)
}

// ForLaunch chooses the backend of a session about to start, once its model is listed.
func (c Chooser) ForLaunch(ctx context.Context, wish Wish) (Choice, error) {
	if wish.Model == "" && modelcatalog.ResolvePolicy(envx.Getenv) == contracts.PolicyGatewayOnly {
		return Choice{}, ErrModelRequired
	}
	c.Models.EnsureListedFor(ctx, c.Installed, wish.Model)
	kind, model, err := c.named(wish)
	if err != nil {
		return Choice{}, err
	}
	plugin, err := pick(kind, c.Installed)
	if err != nil {
		return Choice{}, err
	}
	return Choice{Plugin: plugin, Model: model, Cmd: commandFor(plugin.Manifest.Kind, wish.Cmd, c.Installed)}, nil
}

// Kind names the backend of wish from the models already listed. It does not check that a kind the session names is installed.
func (c Chooser) Kind(wish Wish) (string, error) {
	kind, _, err := c.named(wish)
	if err != nil || kind != "" {
		return kind, err
	}
	plugin, err := pick("", c.Installed)
	return plugin.Manifest.Kind, err
}

// KindOnceListed names the backend of wish after listing its model when no list holds it yet.
func (c Chooser) KindOnceListed(ctx context.Context, wish Wish) (string, error) {
	c.Models.EnsureListedFor(ctx, c.Installed, wish.Model)
	return c.Kind(wish)
}

// KindIfAny names the backend of wish like KindOnceListed, and leaves it empty when nothing designates one.
func (c Chooser) KindIfAny(ctx context.Context, wish Wish) (string, error) {
	kind, err := c.KindOnceListed(ctx, wish)
	if errors.Is(err, ErrNone) || errors.Is(err, ErrUnset) {
		return "", nil
	}
	return kind, err
}

func (c Chooser) named(wish Wish) (string, modelcatalog.Entry, error) {
	if wish.Model == "" {
		return cmp.Or(wish.Vendor, ownerOf(wish.Cmd, c.Installed), Preferred()), modelcatalog.Entry{}, nil
	}
	entry, err := modelcatalog.Lookup(c.Installed, modelcatalog.ResolvePolicy(envx.Getenv), c.Models.Sources(), wish.Model)
	if err != nil {
		return "", modelcatalog.Entry{}, err
	}
	if vendor := cmp.Or(wish.Vendor, Preferred()); vendor != "" && vendor != entry.Vendor {
		return "", modelcatalog.Entry{}, &modelcatalog.BackendMismatchError{Model: wish.Model, Owner: entry.Vendor, Requested: vendor}
	}
	return entry.Vendor, entry, nil
}

func pick(kind string, installed []contracts.Plugin) (contracts.Plugin, error) {
	if kind != "" {
		return pickNamed(kind, installed)
	}
	return pickOnly(installed)
}

func pickNamed(kind string, installed []contracts.Plugin) (contracts.Plugin, error) {
	for idx := range installed {
		if installed[idx].Backend != nil && installed[idx].Manifest.Kind == kind {
			return installed[idx], nil
		}
	}
	return contracts.Plugin{}, &UnknownError{Name: kind}
}

func pickOnly(installed []contracts.Plugin) (contracts.Plugin, error) {
	var only *contracts.Plugin
	for idx := range installed {
		if installed[idx].Backend == nil {
			continue
		}
		if only != nil {
			return contracts.Plugin{}, ErrUnset
		}
		only = &installed[idx]
	}
	if only == nil {
		return contracts.Plugin{}, ErrNone
	}
	return *only, nil
}
