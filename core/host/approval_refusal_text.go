package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func approvalRefusalKey(refusal contracts.ApprovalRefusal) clitext.Key {
	switch refusal {
	case contracts.RefusalInvalid:
		return clitext.ApprovalRefusalInvalid
	case contracts.RefusalTooLarge:
		return clitext.ApprovalRefusalTooLarge
	case contracts.RefusalTooMany:
		return clitext.ApprovalRefusalTooMany
	case contracts.RefusalNoAsker:
		return clitext.ApprovalRefusalNoAsker
	case contracts.RefusalCancelled:
		return clitext.ApprovalRefusalCancelled
	case contracts.RefusalDeadline:
		return clitext.ApprovalRefusalDeadline
	case contracts.RefusalStreamClosed:
		return clitext.ApprovalRefusalStreamClosed
	case contracts.RefusalSendFailed:
		return clitext.ApprovalRefusalSendFailed
	case contracts.RefusalUnclassified:
		return clitext.ApprovalRefusalUnclassified
	}
	return clitext.ApprovalRefusalUnknown
}

func approvalRefusalText(messages *clitext.Messages, lang i18n.Language, refusal contracts.ApprovalRefusal) string {
	return messages.For(lang).Text(approvalRefusalKey(refusal), nil)
}
