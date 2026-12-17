package host

import "github.com/Herrscherd/herrscher/core/internal/authz"

func noConnectorVerbs([]string) authz.ConnectorClass {
	return authz.NotConnector
}
