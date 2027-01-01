package host

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func deviceRigWithPendingApproval(t *testing.T) (deviceRig, <-chan settledRequest) {
	t.Helper()
	approvals := testApprovals(t, named("abc"))
	rig := newDeviceRig(t, func(needs *hubNeeds) { needs.approvals = approvals })
	asked := askAndWait(t, approvals, "", approval.Request{Tool: "Bash", Subject: "ls"})
	lang := fixedLanguage(i18n.English)
	if err := mountApproveFamily(rig.reg, clitext.NewMessages(), lang, rig.st, approvals, consentOver(rig.st, approvals), nil, accessOver(t, rig.st, newSessionTable(tableNeeds{messages: clitext.NewMessages(), language: fixedLanguageSource(i18n.English)})), nil); err != nil {
		t.Fatal(err)
	}
	return rig, asked.settled
}

func TestAnOperatorDeviceAnswersAnApprovalWithTheOperatorVerbs(t *testing.T) {
	rig, answer := deviceRigWithPendingApproval(t)
	creds := rig.pairAndApprove("operator")
	answered := deviceCommand(t, creds, rig.addr, "approve", "deny", "abc")
	if answered.Err != nil {
		t.Fatalf("an operator was refused the answer to an approval: %v", *answered.Err)
	}
	select {
	case verdict := <-answer:
		if verdict.decision != approval.Deny {
			t.Fatalf("the operator's answer was %v, want a denial", verdict.decision)
		}
	case <-time.After(deviceTestTimeout):
		t.Fatal("the operator's answer never reached the pending approval")
	}
}

func TestAMemberDeviceRunsNoOperatorVerbAndAnswersNothing(t *testing.T) {
	rig, answer := deviceRigWithPendingApproval(t)
	creds := rig.pairAndApprove("member")
	resp := deviceCommand(t, creds, rig.addr, "schedule", "add")
	if resp.Err == nil || !strings.Contains(*resp.Err, "`operator`") {
		t.Fatalf("a member ran an operator verb: %+v", resp)
	}
	answered := deviceCommand(t, creds, rig.addr, "approve", "deny", "abc")
	if answered.Err == nil {
		t.Fatalf("a member answered an approval: %+v", answered)
	}
	select {
	case verdict := <-answer:
		t.Fatalf("a member's refused answer still decided the approval: %+v", verdict)
	default:
	}
}

func TestAViewerCannotAnswerAnApproval(t *testing.T) {
	rig, answer := deviceRigWithPendingApproval(t)
	creds := rig.pairAndApprove("viewer")
	for _, verb := range []string{"allow", "deny"} {
		resp := deviceCommand(t, creds, rig.addr, "approve", verb, "abc")
		if resp.Err == nil || !strings.Contains(*resp.Err, "`operator`") {
			t.Fatalf("a viewer ran approve %s: %+v", verb, resp)
		}
	}
	select {
	case verdict := <-answer:
		t.Fatalf("a viewer's refused answer still decided the approval: %+v", verdict)
	default:
	}
}

func TestDeviceListNamesTheRouteAndTheLastConnection(t *testing.T) {
	clock := &steppedClock{now: time.Now().Truncate(time.Second)}
	rig := newDeviceRigAt(t, clock.Now)
	creds := rig.pairAndApprove("viewer")
	clock.advance(time.Hour)
	seenAt := clock.Now()
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("schedule list: %v", *resp.Err)
	}
	list, err := dispatchText(rig.t.Context(), rig.reg, []string{"device", "list"})
	if err != nil {
		t.Fatalf("device list: %v", err)
	}
	if !strings.Contains(list, rig.deviceID().String()) {
		t.Fatalf("device list omits the device: %q", list)
	}
	if !strings.Contains(list, seenAt.Format(time.RFC3339)) {
		t.Fatalf("device list omits the last connection %s: %q", seenAt.Format(time.RFC3339), list)
	}
	if !strings.Contains(list, "route: local listener") {
		t.Fatalf("device list omits the route the device uses: %q", list)
	}
}
