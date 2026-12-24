package modelcatalog

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
)

// Terms are what a session runs under: its vendor, its model, the context window and the rates of that model.
type Terms struct {
	Vendor string
	Model  string
	Window int
	Rates  Rates
}

// TermsOf resolves the terms of one vendor and one model; without a model, the window is the one of the vendor's default model.
type TermsOf func(vendor, modelID string) (Terms, error)

// Terms reads the catalogue once and resolves any number of sessions against it.
func (d *Discovery) Terms(plugins []contracts.Plugin) TermsOf {
	policy := ResolvePolicy(envx.Getenv)
	entries := Known(plugins, policy, d.Sources())
	return func(vendor, modelID string) (Terms, error) {
		terms := Terms{Vendor: vendor, Model: modelID}
		if modelID == "" {
			terms.Window = defaultWindow(entries, vendor)
			return terms, nil
		}
		entry, err := find(entries, policy, modelID)
		if err != nil {
			return terms, err
		}
		terms.Window, terms.Rates = entry.ContextWindow, entry.Rates
		return terms, nil
	}
}

func defaultWindow(entries []Entry, vendor string) int {
	for idx := range entries {
		if entries[idx].Vendor == vendor && entries[idx].Default {
			return entries[idx].ContextWindow
		}
	}
	return 0
}
