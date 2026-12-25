package approvaldesk_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func TestASessionRemembersOnlyWhatItWasAnswered(t *testing.T) {
	var memory approvaldesk.Memory
	listing, building := approval.Request{Tool: "Bash", Subject: "ls"}, approval.Request{Tool: "Bash", Subject: "make"}
	if memory.Agreed(listing) {
		t.Fatal("an empty memory agrees to a request")
	}
	if _, rated := memory.Risk(listing); rated {
		t.Fatal("an empty memory has rated a request")
	}

	memory.Agree(listing)
	memory.RecordRisk(building, approval.RiskMedium)

	if !memory.Agreed(listing) || memory.Agreed(building) {
		t.Fatal("the memory does not agree to exactly the request it was told")
	}
	if risk, rated := memory.Risk(building); !rated || risk != approval.RiskMedium {
		t.Fatalf("risk = %v, %t, want the one recorded", risk, rated)
	}
	if _, rated := memory.Risk(listing); rated {
		t.Fatal("a request that was never rated has a risk")
	}
}
