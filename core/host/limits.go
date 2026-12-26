package host

import "time"

const (
	pingInterval            = 30 * time.Second
	statusInterval          = 60 * time.Second
	backoffFactor           = 2
	bridgeEventBuffer       = 8
	turnQueueCapacity       = 64
	retryJitter             = 0.2
	healthReadHeaderTimeout = 5 * time.Second
)
