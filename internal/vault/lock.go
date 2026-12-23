package vault

import "time"

var (
	lockTimeout       = 5 * time.Second
	lockRetryInterval = 50 * time.Millisecond
)
