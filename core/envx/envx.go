// Package envx resolves the daemon's environment variables under the
// HERRSCHER_ prefix.
package envx

import "os"

// CommandSocketVar names the variable that carries the command socket a session may dial. The daemon sets it, since a
// process on a remote machine cannot derive the path.
const CommandSocketVar = "HERRSCHER_COMMAND_SOCKET"

// SessionVar names the variable that tells a process which session it runs in. The daemon sets it, since a vendor's own
// session id means nothing to the daemon.
const SessionVar = "HERRSCHER_SESSION"

// SessionTokenVar names the variable that carries the token the daemon issued to that session.
const SessionTokenVar = "HERRSCHER_SESSION_TOKEN"

// BackendVar names the variable through which the operator chooses the backend of a session that names none.
const BackendVar = "HERRSCHER_BACKEND"

// Get returns the value of HERRSCHER_<suffix> (possibly empty). Pass the bare
// suffix, e.g. Get("INSTANCE_ID").
func Get(suffix string) string {
	return os.Getenv("HERRSCHER_" + suffix)
}
