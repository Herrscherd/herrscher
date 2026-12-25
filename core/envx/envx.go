// Package envx resolves the daemon's environment variables under the
// HERRSCHER_ prefix.
package envx

import "os"

// CommandSocketVar names the variable that carries the command socket a session may dial. The daemon sets it, since a
// process on a remote machine cannot derive the path.
const CommandSocketVar = "HERRSCHER_COMMAND_SOCKET"

// Get returns the value of HERRSCHER_<suffix> (possibly empty). Pass the bare
// suffix, e.g. Get("INSTANCE_ID").
func Get(suffix string) string {
	return os.Getenv("HERRSCHER_" + suffix)
}
