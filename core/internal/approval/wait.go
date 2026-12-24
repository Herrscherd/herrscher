package approval

import "time"

const (
	// HookWait is how long an approval hook may run before the CLI that started it kills it.
	HookWait = 15 * time.Minute
	// HookAnswerWait is the longest an approval hook waits for its answer: below HookWait, so that it still has time to write a refusal.
	HookAnswerWait = HookWait - 30*time.Second
	// BridgeAnswerWait is the longest the bridge waits for an answer: below HookAnswerWait, so that the refusal the operator reads is the bridge's.
	BridgeAnswerWait = HookWait - time.Minute
	// DeskMargin is the room the desk leaves between its own bound and the answer wait of each path.
	DeskMargin = 30 * time.Second
)

const (
	// DefaultWait is how long a request waits for a human when the operator set nothing: long enough to walk back to a keyboard, short enough that a scheduled turn firing at 3am does not hold its session until breakfast.
	DefaultWait = 5 * time.Minute
	// MinWait is the shortest answer wait the daemon accepts.
	MinWait = time.Minute
	// MaxWait is the longest answer wait the daemon accepts: the bound of the desk on the path that leaves it the least time.
	MaxWait = min(HookAnswerWait, BridgeAnswerWait) - DeskMargin
)
