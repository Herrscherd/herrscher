// Package daemonlink is the client side of the daemon's local sockets: it names them, dials them, runs a command inside
// the daemon and streams its events.
package daemonlink

import (
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const (
	commandStem     = "herrscher-command-"
	eventsStem      = "herrscher-events-"
	sessionStemPart = "-s-"
)

// CommandPath is the operator command socket of the daemon serving instanceID. An empty id names no daemon, so the path
// is empty.
func CommandPath(layout runtimedir.Layout, instanceID string) string {
	return servedPath(layout, commandStem, instanceID)
}

// EventsPath is the socket that streams the events of every session of the daemon serving instanceID. An empty id names
// no daemon, so the path is empty.
func EventsPath(layout runtimedir.Layout, instanceID string) string {
	return servedPath(layout, eventsStem, instanceID)
}

// SessionCommandPath is the command socket of one session of the daemon serving instanceID.
func SessionCommandPath(layout runtimedir.Layout, instanceID, session string) string {
	return socketPath(layout, commandStem+instanceID+sessionStemPart+runtimedir.SafeName(session))
}

// CommandTarget is the command socket this process speaks to: the one its environment names, which is how a process
// spawned inside a session reaches its own, and otherwise the operator socket of instanceID.
func CommandTarget(layout runtimedir.Layout, instanceID string) string {
	if named := NamedSocket(); named != "" {
		return named
	}
	return CommandPath(layout, instanceID)
}

// NamedSocket is the command socket the environment of this process names, empty outside a session.
func NamedSocket() string {
	return strings.TrimSpace(os.Getenv(envx.CommandSocketVar))
}

func servedPath(layout runtimedir.Layout, stem, instanceID string) string {
	if instanceID == "" {
		return ""
	}
	return socketPath(layout, stem+instanceID)
}
