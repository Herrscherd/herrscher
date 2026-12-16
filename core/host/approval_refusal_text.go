package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func approvalRefusalKey(refusal contracts.ApprovalRefusal) messageKey {
	switch refusal {
	case contracts.RefusalInvalid:
		return msgApprovalRefusalInvalid
	case contracts.RefusalTooLarge:
		return msgApprovalRefusalTooLarge
	case contracts.RefusalTooMany:
		return msgApprovalRefusalTooMany
	case contracts.RefusalNoAsker:
		return msgApprovalRefusalNoAsker
	case contracts.RefusalCancelled:
		return msgApprovalRefusalCancelled
	case contracts.RefusalDeadline:
		return msgApprovalRefusalDeadline
	case contracts.RefusalStreamClosed:
		return msgApprovalRefusalStreamClosed
	case contracts.RefusalSendFailed:
		return msgApprovalRefusalSendFailed
	case contracts.RefusalUnclassified:
		return msgApprovalRefusalUnclassified
	}
	return msgApprovalRefusalUnknown
}

func approvalRefusalText(messages *hostMessages, lang i18n.Language, refusal contracts.ApprovalRefusal) string {
	return messages.text(lang, approvalRefusalKey(refusal), nil)
}
