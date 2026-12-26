package checkout

import (
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const sshHostKeyRefusal = "Host key verification failed."

// HostKeyUnconfirmedError is a git command whose ssh had to ask whether the unknown host key of the
// remote is trusted, where nobody can answer.
type HostKeyUnconfirmedError struct {
	failed FailedError
}

// Error names the verb of the command and what ssh was waiting for.
func (e HostKeyUnconfirmedError) Error() string {
	return e.failed.Error() + ": the host key of the remote is not known"
}

// Unwrap returns the failure of the command, with its output.
func (e HostKeyUnconfirmedError) Unwrap() error { return e.failed }

// MessageKey returns the catalog key of the message that says how to confirm the key.
func (HostKeyUnconfirmedError) MessageKey() clitext.Key { return clitext.GitHostKeyUnconfirmed }

// MessageParams returns no parameter, since the message has none.
func (HostKeyUnconfirmedError) MessageParams() clitext.Params { return nil }

type outputError string

func (e outputError) Error() string { return string(e) }

// Reason returns what to tell a person about the failed git command err holds: the
// [HostKeyUnconfirmedError] when it is one, else the output of git as it is. It returns nil when git
// wrote nothing or err holds no failed git command.
func Reason(err error) error {
	if unconfirmed, ok := errors.AsType[HostKeyUnconfirmedError](err); ok {
		return unconfirmed
	}
	if failed, ok := errors.AsType[FailedError](err); ok && failed.Output != "" {
		return outputError(failed.Output)
	}
	return nil
}

func waitedForHostKey(output string) bool {
	first, _, _ := strings.Cut(output, "\n")
	return strings.TrimSpace(first) == sshHostKeyRefusal
}
