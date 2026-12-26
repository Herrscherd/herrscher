package clitext

import "github.com/Herrscherd/herrscher-contracts/i18n"

// BackendName returns the name to show for the backend of vendor, and words that point at it when vendor is empty.
func (m *Messages) BackendName(lang i18n.Language, vendor string) string {
	if vendor == "" {
		return m.For(lang).Text(SessionBackendUnnamed, nil)
	}
	return vendor
}
