package host

import contracts "github.com/Herrscherd/herrscher-contracts"

func approvalID(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.ApprovalEvent:
		return body.ID
	case contracts.ApprovalRiskEvent:
		return body.ID
	case contracts.ApprovalSubjectEvent:
		return body.ID
	case contracts.ApprovalAnsweredEvent:
		return body.ID
	}
	return ""
}

func approvalText(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.ApprovalEvent:
		return body.Deadline
	case contracts.ApprovalRiskEvent:
		return string(body.Risk)
	case contracts.ApprovalSubjectEvent:
		return body.Subject
	case contracts.ApprovalAnsweredEvent:
		return string(body.Outcome)
	}
	return ""
}
