package clitext

// Keys of the failures of the approval hook.
const (
	HookAnswerUnreadable         = "cli.hook.answer_unreadable"
	HookApprovalAnswerInvalid    = "cli.hook.approval_answer_invalid"
	HookApprovalAnswerMismatch   = "cli.hook.approval_answer_mismatch"
	HookApprovalAnswerUnreadable = "cli.hook.approval_answer_unreadable"
	HookApprovalForeignPeer      = "cli.hook.approval_foreign_peer"
	HookApprovalProtocolMismatch = "cli.hook.approval_protocol_mismatch"
	HookApprovalRequestTooLarge  = "cli.hook.approval_request_too_large"
	HookApprovalSocketFailed     = "cli.hook.approval_socket_failed"
	HookApprovalTimeout          = "cli.hook.approval_timeout"
	HookCancelled                = "cli.hook.cancelled"
	HookDaemonFailed             = "cli.hook.daemon_failed"
	HookDecisionUnwritable       = "cli.hook.decision_unwritable"
	HookNamesNoTool              = "cli.hook.names_no_tool"
	HookNoDaemon                 = "cli.hook.no_daemon"
	HookNoSession                = "cli.hook.no_session"
	HookNoToken                  = "cli.hook.no_token"
	HookOtherEvent               = "cli.hook.other_event"
	HookPayloadTooLarge          = "cli.hook.payload_too_large"
	HookPayloadUnreadable        = "cli.hook.payload_unreadable"
)

func hookKeys() map[Key][]string {
	return map[Key][]string{
		HookAnswerUnreadable:         nil,
		HookApprovalAnswerInvalid:    nil,
		HookApprovalAnswerMismatch:   nil,
		HookApprovalAnswerUnreadable: nil,
		HookApprovalForeignPeer:      nil,
		HookApprovalProtocolMismatch: nil,
		HookApprovalRequestTooLarge:  nil,
		HookApprovalSocketFailed:     nil,
		HookApprovalTimeout:          {ParamWait},
		HookCancelled:                nil,
		HookDaemonFailed:             nil,
		HookDecisionUnwritable:       {ParamDecision},
		HookNamesNoTool:              nil,
		HookNoDaemon:                 {ParamSocket},
		HookNoSession:                {ParamVariable},
		HookNoToken:                  {ParamVariable},
		HookOtherEvent:               {ParamEvent, ParamExpected},
		HookPayloadTooLarge:          nil,
		HookPayloadUnreadable:        nil,
	}
}
