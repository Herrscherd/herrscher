// Package control is the bridge's control channel: a per-session local socket
// (or named pipe on Windows) the daemon hub accepts on and the bridge dials.
package control

import (
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func instancePrefix(instanceID string) string {
	return runtimedir.SafeName(instanceID) + instanceSeparator
}

const instanceSeparator = "."

// RemoteSocketPath is SocketPath for another machine, inside remoteDir: the
// private runtime directory of the remote user, as the supervisor resolves it
// over ssh. It carries the instance for the same reason SocketPath does: two
// daemons forwarding a session of one name to one host would otherwise fight
// over the same path.
func RemoteSocketPath(remoteDir, instanceID, session string) string {
	return runtimedir.Name(remoteDir, "herrscher-control-"+instancePrefix(instanceID)+runtimedir.SafeName(session))
}

// RemoteCommandSocketPath is where a remote session's `herrscher <verb>` dials
// its own command socket, inside remoteDir, once the launch has forwarded it
// there.
//
// Its own, and not the daemon's operator socket: which socket a connection
// arrives on is what tells the daemon who is calling, so forwarding the
// operator's would hand every agent on every host the operator's authority.
//
// It is named after the session for a second reason, older than that one. Two
// sessions on one host would otherwise ask for one path: the second launch
// finds it taken and dies on ExitOnForwardFailure, and clearing it first cuts
// the first session's agent off from the daemon. One path per session costs a
// socket file and makes both failures unrepresentable.
func RemoteCommandSocketPath(remoteDir, instanceID, session string) string {
	return runtimedir.Name(remoteDir, "herrscher-command-"+instancePrefix(instanceID)+runtimedir.SafeName(session))
}

// SessionVar tells a process spawned inside a session which session it belongs
// to. The approval hook needs it: a vendor CLI's own session id is the
// vendor's, and the daemon knows nothing about it. It lives here rather than in
// core/host because the supervisor is what sets it, and core/host imports the
// supervisor, not the other way round.
const SessionVar = "HERRSCHER_SESSION"

// ApprovalKeyVar carries the token the daemon issued to a session at launch.
const ApprovalKeyVar = "HERRSCHER_SESSION_TOKEN"

// Daemon credentials, which a remote host never receives.
const (
	GatewayURLVar  = "NEUBLOX_GATEWAY_URL"
	GatewayAuthVar = "NEUBLOX_GATEWAY_TOKEN"
	AnnounceKeyVar = "HERRSCHER_ANNOUNCE_KEY"
)
