package gitenv

import (
	"context"
	"slices"
	"strings"
)

// NonInteractive stops git from asking for credentials on a terminal, so a refused login fails at once instead of waiting.
const NonInteractive = "GIT_TERMINAL_PROMPT=0"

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
