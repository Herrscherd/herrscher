package modelcatalog

import (
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
)

// CheckChoice refuses a model no backend serves, or one that another backend than the requested vendor serves.
func (d *Discovery) CheckChoice(ctx context.Context, plugins []contracts.Plugin, vendor, modelID string) error {
	owner, err := d.VendorOf(ctx, plugins, modelID)
	if err != nil {
		return err
	}
	if vendor != "" && vendor != owner {
		return &BackendMismatchError{Model: modelID, Owner: owner, Requested: vendor}
	}
	return nil
}

// VendorOf returns the backend that serves a model.
func (d *Discovery) VendorOf(ctx context.Context, plugins []contracts.Plugin, modelID string) (string, error) {
	d.EnsureListedFor(ctx, plugins, modelID)
	entry, err := Lookup(plugins, ResolvePolicy(envx.Getenv), d.Sources(), modelID)
	if err != nil {
		return "", err
	}
	return entry.Vendor, nil
}

// CheckEffort refuses an effort level the launch command already sets, one given without a model, or one the model does not offer.
func (d *Discovery) CheckEffort(ctx context.Context, plugins []contracts.Plugin, command, modelID, effort string) error {
	d.EnsureListedFor(ctx, plugins, modelID)
	if launchcmd.Effort(command) != "" {
		return &EffortAlreadySetError{}
	}
	if modelID == "" {
		return &EffortNeedsModelError{Effort: effort}
	}
	entry, err := Lookup(plugins, ResolvePolicy(envx.Getenv), d.Sources(), modelID)
	if err != nil {
		return err
	}
	if !slices.Contains(entry.Efforts, effort) {
		return &UnsupportedEffortError{Model: modelID, Effort: effort, Offered: entry.Efforts}
	}
	return nil
}
