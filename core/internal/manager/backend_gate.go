package manager

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

// BackendDisabledError refuses a new session on a backend the configuration disables.
type BackendDisabledError struct {
	Vendor string
}

// Error says the refusal in English.
func (e *BackendDisabledError) Error() string {
	return fmt.Sprintf("backend %q is disabled in the configuration; run: %s", e.Vendor, e.command())
}

// Phrase says the refusal in the language of the reader.
func (e *BackendDisabledError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.ModelBackendDisabled, map[string]any{clitext.ParamVendor: e.Vendor, clitext.ParamCommand: e.command()})
}

func (e *BackendDisabledError) command() string {
	return "herrscher config set " + config.BackendEnabledKey(e.Vendor) + " true"
}

// SetBackendEnabled wires the configuration check that a backend is on; nil skips the check.
func (h *Handler) SetBackendEnabled(fn func(vendor string) bool) { h.backendEnabled = fn }

func (h *Handler) checkBackendEnabled(vendor string) error {
	if vendor == "" || h.backendEnabled == nil || h.backendEnabled(vendor) {
		return nil
	}
	return &BackendDisabledError{Vendor: vendor}
}
