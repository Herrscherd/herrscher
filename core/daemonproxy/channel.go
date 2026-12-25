// Package daemonproxy carries a socket of the daemon over ssh: Run relays one on the machine of the daemon, and Dial
// starts that relay from another machine.
package daemonproxy

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Verb is the subcommand of the operator CLI that calls Run, the one Dial runs on the remote machine.
const Verb = "proxy"

// Channel is one local socket of the daemon that a route over ssh may carry.
type Channel int

const (
	// Command is the operator command socket: one request line, one answer.
	Command Channel = iota + 1
	// Events is the events socket, a stream of NDJSON lines.
	Events
)

var errUnknownChannel = localized.NewSentinel(clitext.HostFaultProxyUnknownChannel, "unknown proxy channel: use command or events")

// ParseChannel reads the channel name of herrscher proxy: command or events.
func ParseChannel(name string) (Channel, error) {
	switch name {
	case Command.String():
		return Command, nil
	case Events.String():
		return Events, nil
	}
	return 0, errUnknownChannel
}

// String is the name of the channel on the command line.
func (c Channel) String() string {
	switch c {
	case Command:
		return "command"
	case Events:
		return "events"
	}
	return ""
}

func (c Channel) socket(layout runtimedir.Layout, instanceID string) (string, error) {
	switch c {
	case Command:
		return daemonlink.CommandPath(layout, instanceID), nil
	case Events:
		return daemonlink.EventsPath(layout, instanceID), nil
	}
	return "", errUnknownChannel
}
