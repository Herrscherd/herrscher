package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/slug"
)

// Parameter names of the session watch and attach commands, read by their client parser.
const (
	SessionWatchParamName      = sessioncmd.WatchName
	SessionWatchParamSince     = sessioncmd.WatchSince
	SessionWatchParamHistory   = sessioncmd.WatchHistory
	SessionWatchParamSinceTurn = sessioncmd.WatchSinceTurn
)

// ParseSessionFollow analyses the arguments of session watch and attach, without any daemon state.
func ParseSessionFollow(messages *clitext.Messages, args []string) (contracts.Input, error) {
	return sessioncmd.ParseWatch(messages, nsSession, args)
}

// SessionSlug is the name the daemon files a session under when it is created or looked up from name.
func SessionSlug(name string) string {
	return slug.Of(name)
}
