package host

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestEveryApprovalRiskIsAWordTheProtocolCarries(t *testing.T) {
	risks := []approval.Risk{approval.RiskLow, approval.RiskMedium, approval.RiskHigh}
	if len(risks) != len(protocol.ApprovalRisks()) {
		t.Fatalf("the daemon has %d risks, the protocol names %v", len(risks), protocol.ApprovalRisks())
	}
	for _, risk := range risks {
		if !slices.Contains(protocol.ApprovalRisks(), risk.String()) {
			t.Fatalf("risk %q is not an approval_risk the protocol carries: %v", risk, protocol.ApprovalRisks())
		}
	}
}

func TestEveryAccessScopeIsAnApprovalOutcomeTheProtocolCarries(t *testing.T) {
	for _, scope := range accessScopes() {
		if !slices.Contains(protocol.ApprovalOutcomes(), scope.String()) {
			t.Fatalf("access scope %q is not an approval_answered outcome: %v", scope, protocol.ApprovalOutcomes())
		}
	}
}
