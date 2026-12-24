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
	sessionSpawnLimit  = manager.HostRoomWait + manager.CloneTimeout
	modelsRefreshLimit = 2 * time.Minute
	seedLimit          = seedMaxTurnTimeout + seedConsolidateTimeout + 2*seedJoinGrace + persistWriteGrace
	handoffLimit       = manager.CloneTimeout + handoffBriefWait
)
