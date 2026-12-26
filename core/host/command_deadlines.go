package host

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/manager"
)

const (
	sessionGitLimit    = time.Minute
	sessionRemoteLimit = time.Minute
	sessionMergeLimit  = 2 * sessionGitLimit
	forgeLimit         = time.Minute
	forgeAccountLimit  = 3 * time.Second
	sessionSpawnLimit  = manager.HostRoomWait + manager.CloneTimeout
	modelsRefreshLimit = 2 * time.Minute
	seedLimit          = seedMaxTurnTimeout + seedConsolidateTimeout + 2*seedJoinGrace + persistWriteGrace
	handoffBriefWait   = 10 * time.Minute
	handoffLimit       = manager.CloneTimeout + handoffBriefWait
)
