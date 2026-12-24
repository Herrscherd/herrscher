package host

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func TestFifthWrongPairingCodeClosesTheWindowAtTheListener(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	_, parsed := rig.openWindow("viewer")
	for attempt := 1; attempt <= 5; attempt++ {
		wrong, err := devices.ParsePairingCode(wrongCodeLike(parsed.String()))
		if err != nil {
			t.Fatal(err)
		}
		if err := pairWithin(t, rig, wrong, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("wrong code %d = %v, want the generic refusal", attempt, err)
		}
	}
	if err := pairWithin(t, rig, parsed, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("the right code after five wrong ones = %v, want the generic refusal", err)
	}
	if n := len(rig.st.DeviceRegistry().Devices); n != 0 {
		t.Fatalf("a window closed by wrong codes enrolled %d devices", n)
	}
}

func deviceRigWithPendingApproval(t *testing.T) (deviceRig, chan approvalVerdict) {
	t.Helper()
	rig := newDeviceRig(t, time.Now)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	answer := make(chan approvalVerdict, 1)
	approvals.m["abc"] = &pendingApproval{id: "abc", req: approval.Request{Tool: "Bash", Subject: "ls"}, answer: answer, deadline: time.Now().Add(time.Hour)}
	rig.hub.approvals = approvals
	lang := fixedLanguage(i18n.English)
	if err := mountApproveFamily(rig.reg, clitext.NewMessages(), lang, io.Discard, rig.st, nil, approvals, nil, accessOver(t, rig.st, newSessionTable(clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)), nil); err != nil {
		t.Fatal(err)
	}
	return rig, answer
}

func TestAnOperatorDeviceAnswersAnApprovalWithTheOperatorVerbs(t *testing.T) {
	rig, answer := deviceRigWithPendingApproval(t)
	creds, _ := rig.pairAndApprove("operator")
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
	creds, _ := rig.pairAndApprove("member")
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
	creds, _ := rig.pairAndApprove("viewer")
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
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove("viewer")
	clock.advance(time.Hour)
	seenAt := clock.Now()
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("schedule list: %v", *resp.Err)
	}
	list, err := dispatchDevice(rig.t, rig.reg, "device", "list")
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

func pairWithin(t *testing.T, rig deviceRig, code devices.PairingCode, key *ecdsa.PrivateKey) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(rig.t.Context(), deviceTestTimeout)
	defer cancel()
	_, err := PairDevice(ctx, rig.addr, code, rig.pin(), key)
	return err
}
