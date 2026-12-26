// Package sshpolicy says how ssh behaves when herrscher starts it: it asks nothing on the terminal and does not wait long for a host.
package sshpolicy

import "strings"

const (
	noPrompt       = "BatchMode=yes"
	connectTimeout = "ConnectTimeout=10"
)

// Options returns the arguments every ssh and scp call starts with.
func Options() []string {
	return []string{"-o", noPrompt, "-o", connectTimeout}
}

// GitCommand returns the ssh command git runs to reach a remote under the same policy.
func GitCommand() string {
	return "ssh " + strings.Join(Options(), " ")
}
