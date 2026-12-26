package gitenv

import (
	"bytes"
	"context"
	"slices"
	"strings"
)

// NonInteractive stops git from asking for credentials on a terminal, so a refused login fails at once instead of waiting.
const NonInteractive = "GIT_TERMINAL_PROMPT=0"

// SSHCommand is the ssh git runs when it must neither ask a question on the terminal nor wait long for a host.
const SSHCommand = "ssh -o BatchMode=yes -o ConnectTimeout=10"

const (
	pushURLSuffix    = ".pushurl"
	insteadOfSegment = "insteadof"
	pushInsteadOf    = "pushinsteadof"
	urlPrefix        = "url."
)

// RemoteRedirectionError reports a configuration key that sends git to another address than the one its remote names.
type RemoteRedirectionError struct {
	Key string
}

func (refusal RemoteRedirectionError) Error() string {
	return "the repository redirects its remote with " + refusal.Key
}

// RefuseRemoteRedirection returns a RemoteRedirectionError when the local configuration of dir sends the fetches or pushes of remote elsewhere: a pushurl, or an insteadOf or pushInsteadOf rewrite.
func RefuseRemoteRedirection(ctx context.Context, dir, remote string) error {
	entries, err := listOwnEntries(ctx, dir, nil)
	if err != nil {
		return err
	}
	for _, current := range localEntries(entries) {
		if redirectsRemote(current.key, remote) {
			return RemoteRedirectionError{Key: current.key}
		}
	}
	return nil
}

func redirectsRemote(key, remote string) bool {
	lower := strings.ToLower(key)
	if lower == "remote."+strings.ToLower(remote)+pushURLSuffix {
		return true
	}
	return strings.HasPrefix(lower, urlPrefix) && slices.Contains([]string{insteadOfSegment, pushInsteadOf}, lastSegment(lower))
}

// OriginReadError reports a directory whose origin git cannot read.
type OriginReadError struct {
	Dir string
	Msg string
}

func (e *OriginReadError) Error() string {
	return "read origin of " + e.Dir + ": " + e.Msg
}

// NoOriginError reports a repository whose origin has no address.
type NoOriginError struct {
	Dir string
}

func (e *NoOriginError) Error() string {
	return e.Dir + " has no origin remote"
}

// Origin returns the address of the origin remote of the repository at dir.
func Origin(ctx context.Context, dir string) (string, error) {
	command := CommandIn(ctx, dir, "remote", "get-url", "origin")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		said := strings.TrimSpace(stderr.String())
		if said == "" {
			said = err.Error()
		}
		return "", &OriginReadError{Dir: dir, Msg: said}
	}
	address := strings.TrimSpace(stdout.String())
	if address == "" {
		return "", &NoOriginError{Dir: dir}
	}
	return address, nil
}
