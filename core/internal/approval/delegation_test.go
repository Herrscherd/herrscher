package approval

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAWorkerIsGrantedAModeItsLeaderCovers(t *testing.T) {
	for _, tc := range []struct {
		name      string
		leader    string
		standing  string
		requested string
		want      string
		refusal   error
	}{
		{"nothing asked, the standing mode suits", "bypass", "ask", "", "", nil},
		{"nothing asked, the leader is stricter", "plan", "bypass", "", "plan", nil},
		{"nothing asked, neither mode known", "", "", "", "", nil},
		{"a leader without a mode runs under the standing one", "", "bypass", "auto", "auto", nil},
		{"a daemon without a mode asks", "", "", "bypass", "", ErrEscalation},
		{"a stricter mode", "bypass", "ask", "plan", "plan", nil},
		{"a wider mode", "plan", "bypass", "bypass", "", ErrEscalation},
		{"smart under accept-edits", "accept-edits", "bypass", "smart", "", ErrEscalation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewDelegation(tc.leader, tc.standing).Grant(tc.requested)
			if got != tc.want || !errors.Is(err, tc.refusal) {
				t.Fatalf("Grant = %q, %v, want %q, %v", got, err, tc.want, tc.refusal)
			}
		})
	}
}

func TestAModeGrantedEarlierIsRefusedOnceTheLeaderIsLowered(t *testing.T) {
	for _, tc := range []struct {
		name     string
		leader   string
		standing string
		granted  string
		refusal  error
	}{
		{"still covered", "bypass", "ask", "auto", nil},
		{"lowered below", "plan", "ask", "bypass", ErrEscalation},
		{"no mode granted, the standing one is covered", "bypass", "ask", "", nil},
		{"no mode granted, the standing one is wider", "plan", "bypass", "", ErrEscalation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := NewDelegation(tc.leader, tc.standing).Allow(tc.granted); !errors.Is(err, tc.refusal) {
				t.Fatalf("Allow = %v, want %v", err, tc.refusal)
			}
		})
	}
}

func TestAnUnknownModeIsNamed(t *testing.T) {
	_, granting := NewDelegation("bypass", "ask").Grant("whatever")
	for name, err := range map[string]error{"checking": CheckMode("whatever"), "granting": granting} {
		t.Run(name, func(t *testing.T) {
			unknown, found := errors.AsType[*UnknownModeError](err)
			if !found || unknown.Mode != "whatever" {
				t.Fatalf("err = %v, want the unknown mode named", err)
			}
			if notice := unknown.Notice(); notice.Code != contracts.CodeUnknownApprovalMode {
				t.Fatalf("notice code = %v, want %v", notice.Code, contracts.CodeUnknownApprovalMode)
			}
		})
	}
	for _, mode := range ModeNames() {
		if err := CheckMode(mode); err != nil {
			t.Errorf("CheckMode(%q) = %v, want none", mode, err)
		}
	}
}
