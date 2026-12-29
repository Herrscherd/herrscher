package host

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestEveryApprovalRiskIsAWordTheProtocolCarries(t *testing.T) {
	risks := approval.Risks()
	if len(risks) != len(contracts.ApprovalRisks()) {
		t.Fatalf("the daemon has %d risks, the protocol names %v", len(risks), contracts.ApprovalRisks())
	}
	for _, risk := range risks {
		if !slices.Contains(contracts.ApprovalRisks(), contracts.ApprovalRisk(risk.String())) {
			t.Fatalf("risk %q is not an approval_risk the protocol carries: %v", risk, contracts.ApprovalRisks())
		}
	}
}

func TestEveryAccessAnswerIsAnApprovalOutcomeTheProtocolCarries(t *testing.T) {
	for _, answer := range connection.Answers() {
		if !slices.Contains(contracts.ApprovalOutcomes(), contracts.ApprovalOutcome(answer.String())) {
			t.Fatalf("access answer %q is not an approval_answered outcome: %v", answer, contracts.ApprovalOutcomes())
		}
	}
}
