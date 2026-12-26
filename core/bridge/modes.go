package bridge

import "time"

const (
	dirPrivate    = 0o700
	fileSecret    = 0o600
	maxRedirects  = 10
	dialTimeout   = 30 * time.Second
	dialKeepAlive = 30 * time.Second
	skillPartsCap = 2
)
