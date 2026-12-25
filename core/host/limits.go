package host

import (
	"os"
	"time"
)

const (
	maxHookInput            = 1 << 20
	ownerOnlyFileMode       = os.FileMode(0o600)
	pingInterval            = 30 * time.Second
	statusInterval          = 60 * time.Second
	backoffFactor           = 2
	bridgeEventBuffer       = 8
	turnQueueCapacity       = 64
	pollBatchSize           = 100
	retryJitter             = 0.2
	privateDirMode          = os.FileMode(0o750)
	healthReadHeaderTimeout = 5 * time.Second
)
