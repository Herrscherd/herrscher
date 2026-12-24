package clitext

const (
	ApprovalDenialWithoutReason = "cli.approval.denial_without_reason"
	ApprovalDenied              = "cli.approval.denied"
	ApprovalEnded               = "cli.approval.ended"
	ApprovalFleetFull           = "cli.approval.fleet_full"
	ApprovalHint                = "cli.approval.hint"
	ApprovalLedgerFailed        = "cli.approval.ledger_failed"
	ApprovalNoDesk              = "cli.approval.no_desk"
	ApprovalNoExactSubject      = "cli.approval.no_exact_subject"
	ApprovalNoRuleStore         = "cli.approval.no_rule_store"
	ApprovalOperatorRefused     = "cli.approval.operator_refused"
	ApprovalPlanMode            = "cli.approval.plan_mode"
	ApprovalPickNotOwned        = "cli.approval.pick_not_owned"
	ApprovalPickMalformed       = "cli.approval.pick_malformed"
	ApprovalPolicyDenied        = "cli.approval.policy_denied"
	ApprovalPrompt              = "cli.approval.prompt"
	ApprovalRefusalCancelled    = "cli.approval.refusal.cancelled"
	ApprovalRefusalDeadline     = "cli.approval.refusal.deadline"
	ApprovalRefusalInvalid      = "cli.approval.refusal.invalid"
	ApprovalRefusalNoAsker      = "cli.approval.refusal.no_asker"
	ApprovalRefusalSendFailed   = "cli.approval.refusal.send_failed"
	ApprovalRefusalStreamClosed = "cli.approval.refusal.stream_closed"
	ApprovalRefusalTooLarge     = "cli.approval.refusal.too_large"
	ApprovalRefusalTooMany      = "cli.approval.refusal.too_many"
	ApprovalRefusalUnclassified = "cli.approval.refusal.unclassified"
	ApprovalRefusalUnknown      = "cli.approval.refusal.unknown"
	ApprovalRequestNotWaiting   = "cli.approval.request_not_waiting"
	ApprovalRequestUnreadable   = "cli.approval.request_unreadable"
	ApprovalRuleNotSaved        = "cli.approval.rule_not_saved"
	ApprovalSecretNotRuled      = "cli.approval.secret_not_ruled"
	ApprovalSessionFull         = "cli.approval.session_full"
	ApprovalSessionNotRunning   = "cli.approval.session_not_running"
	ApprovalSmartNoModel        = "cli.approval.smart_no_model"
	ApprovalSmartRateFailed     = "cli.approval.smart_rate_failed"
	ApprovalTimeout             = "cli.approval.timeout"
	ApprovalUnknownConsumer     = "cli.approval.unknown_consumer"
)

func approvalKeys() map[Key][]string {
	return map[Key][]string{
		ApprovalDenialWithoutReason: nil,
		ApprovalDenied:              {ParamRequest},
		ApprovalEnded:               {ParamRequest},
		ApprovalFleetFull:           {ParamLimit, ParamRequest},
		ApprovalHint:                {ParamCommand, ParamHelp},
		ApprovalLedgerFailed:        {ParamError},
		ApprovalNoDesk:              nil,
		ApprovalNoExactSubject:      {ParamRequest},
		ApprovalNoRuleStore:         {ParamRequest},
		ApprovalOperatorRefused:     nil,
		ApprovalPlanMode:            {ParamRequest},
		ApprovalPickNotOwned:        {ParamName},
		ApprovalPickMalformed:       {ParamName},
		ApprovalPolicyDenied:        {ParamRequest},
		ApprovalPrompt:              {ParamRequest},
		ApprovalRefusalCancelled:    nil,
		ApprovalRefusalDeadline:     nil,
		ApprovalRefusalInvalid:      nil,
		ApprovalRefusalNoAsker:      nil,
		ApprovalRefusalSendFailed:   nil,
		ApprovalRefusalStreamClosed: nil,
		ApprovalRefusalTooLarge:     nil,
		ApprovalRefusalTooMany:      nil,
		ApprovalRefusalUnclassified: nil,
		ApprovalRefusalUnknown:      nil,
		ApprovalRequestNotWaiting:   {ParamRequest},
		ApprovalRequestUnreadable:   nil,
		ApprovalRuleNotSaved:        {ParamRequest, ParamRule},
		ApprovalSecretNotRuled:      {ParamRequest},
		ApprovalSessionFull:         {ParamLimit, ParamRequest, ParamSession},
		ApprovalSessionNotRunning:   {ParamRequest, ParamSession},
		ApprovalSmartNoModel:        {ParamRequest},
		ApprovalSmartRateFailed:     {ParamRequest},
		ApprovalTimeout:             {ParamRequest, ParamWait},
		ApprovalUnknownConsumer:     nil,
	}
}
