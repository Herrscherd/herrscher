package state

import "time"

const (
	// HookWaitCut is how long the vendor lets an approval hook run before it kills the hook.
	HookWaitCut = 900 * time.Second
	// HookAnswerMargin is the room the hook path leaves for its answer before HookWaitCut.
	HookAnswerMargin = 30 * time.Second
	// BridgeAnswerMargin is the room the bridge path leaves for its answer before HookWaitCut.
	BridgeAnswerMargin = 60 * time.Second
	// DeskAnswerMargin is the room the desk leaves between its own bound and the answer wait of each path.
	DeskAnswerMargin = 30 * time.Second
	// MaxApprovalWait is the longest answer wait the daemon defaults accept, the common ceiling of the approval paths.
	MaxApprovalWait = min(
		HookWaitCut-BridgeAnswerMargin-DeskAnswerMargin,
		HookWaitCut-HookAnswerMargin-DeskAnswerMargin,
	)
)
