package forgeport

import contracts "github.com/Herrscherd/herrscher-contracts"

// Family returns the kind of the first forge plugin registered, or the empty string when there is none.
func Family() string {
	plugins := contracts.Default.Forges()
	if len(plugins) == 0 {
		return ""
	}
	return plugins[0].Manifest.Kind
}
