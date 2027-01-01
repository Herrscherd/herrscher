package host

import "time"

const (
	pingInterval            = 30 * time.Second
	statusInterval          = 60 * time.Second
	turnQueueCapacity       = 64
	healthReadHeaderTimeout = 5 * time.Second
)
