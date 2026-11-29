package host

import (
	"errors"
)

// ProxyVerb is the subcommand that the operator CLI and DialProxy run on the remote machine.
const ProxyVerb = "proxy"

// ProxyChannel is one local socket of the daemon that a route over ssh may carry.
type ProxyChannel int

const (
	// ProxyCommand is the operator command socket: one request line, one answer.
	ProxyCommand ProxyChannel = iota + 1
	// ProxyEvents is the events socket, a stream of NDJSON lines.
	ProxyEvents
)

var (
	errUnknownProxyChannel      = errors.New("unknown proxy channel: use command or events")
	errProxyDaemonAbsent        = errors.New("the herrscher daemon does not answer on this machine: start it with herrscher serve")
	errProxyDialFailed          = errors.New("the herrscher daemon socket cannot be opened")
	errProxyUnsupportedPlatform = errors.New("herrscher proxy is not available on Windows: the route needs a socket that can end its write side")
	errProxyNoHalfClose         = errors.New("the socket cannot end its write side")
)

// ParseProxyChannel reads the channel name of herrscher proxy: command or events.
func ParseProxyChannel(name string) (ProxyChannel, error) {
	switch name {
	case ProxyCommand.String():
		return ProxyCommand, nil
	case ProxyEvents.String():
		return ProxyEvents, nil
	}
	return 0, errUnknownProxyChannel
}

// String is the name of the channel on the command line.
func (c ProxyChannel) String() string {
	switch c {
	case ProxyCommand:
		return "command"
	case ProxyEvents:
		return "events"
	}
	return ""
}
