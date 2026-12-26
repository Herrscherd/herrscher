// Package launch decides what a session runs on: its command, its provider, its model, and the account or connection that pays for it.
package launch

const defaultBackend = "stream"

// Wish is what the caller asks a session to run on. An empty field leaves the choice to the agent, then to the daemon. NoAgent asks for a session without any agent, not even the default one.
type Wish struct {
	Cmd     string
	Backend string
	Agent   string
	NoAgent bool
	Vendor  string
	Model   string
	Effort  string
}

// Runtime is what a session runs on. CmdGiven tells a command its caller wrote from the default one.
type Runtime struct {
	Cmd      string
	CmdGiven bool
	Backend  string
	Agent    string
	Vendor   string
	Model    string
}

// Profile is what an agent sets for the sessions it runs.
type Profile struct {
	Vendor         string
	Model          string
	Account        string
	FallbackModel  string
	FallbackVendor string
	KeepsAccount   bool
}
