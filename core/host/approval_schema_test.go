package host

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestEveryApprovalRiskIsAWordTheProtocolCarries(t *testing.T) {
	risks := approval.Risks()
	if len(risks) != len(protocol.ApprovalRisks()) {
		t.Fatalf("the daemon has %d risks, the protocol names %v", len(risks), protocol.ApprovalRisks())
	}
	for _, risk := range risks {
		if !slices.Contains(protocol.ApprovalRisks(), risk.String()) {
			t.Fatalf("risk %q is not an approval_risk the protocol carries: %v", risk, protocol.ApprovalRisks())
		}
	}
}

func TestEveryAccessAnswerIsAnApprovalOutcomeTheProtocolCarries(t *testing.T) {
	for _, answer := range connection.Answers() {
		if !slices.Contains(protocol.ApprovalOutcomes(), answer.String()) {
			t.Fatalf("access answer %q is not an approval_answered outcome: %v", answer, protocol.ApprovalOutcomes())
		}
	}
}
