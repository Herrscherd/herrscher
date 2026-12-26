package host

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

const (
	sessionGitLimit    = time.Minute
	sessionRemoteLimit = time.Minute
	sessionMergeLimit  = 2 * sessionGitLimit
	forgeLimit         = time.Minute
	forgeAccountLimit  = 3 * time.Second
	sessionSpawnLimit  = lifecycle.RoomWait + workplace.CloneTimeout
	modelsRefreshLimit = 2 * time.Minute
	seedLimit          = seedMaxTurnTimeout + seedConsolidateTimeout + 2*seedJoinGrace + persistWriteGrace
	handoffBriefWait   = 10 * time.Minute
	handoffLimit       = workplace.CloneTimeout + handoffBriefWait
)
