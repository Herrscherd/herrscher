package forgeport

import contracts "github.com/Herrscherd/herrscher-contracts"

func Family() string {
	plugins := contracts.Default.Forges()
	if len(plugins) == 0 {
		return ""
	}
	return plugins[0].Manifest.Kind
}
