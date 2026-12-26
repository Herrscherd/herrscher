package manager

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

func enforcingGate(string) (string, string) { return string(contracts.GrainTool), "" }

func silentGate(string) (string, string) { return "", "the agent exposes no permission hook" }

func TestCheckWorkerModeHoldsAGatedModeOnlyWhereAHookEnforcesIt(t *testing.T) {
	for _, mode := range []string{"ask", "accept-edits", "plan", "auto", "strict", "smart"} {
		if err := CheckWorkerMode(enforcingGate, "w", "banyan", mode); err != nil {
			t.Fatalf("enforcing vendor refused %s: %v", mode, err)
		}
		if err := CheckWorkerMode(silentGate, "w", "cypress", mode); err == nil {
			t.Fatalf("silent vendor accepted %s", mode)
		}
	}
}

func TestCheckWorkerModeAlwaysHoldsBypass(t *testing.T) {
	if err := CheckWorkerMode(silentGate, "w", "cypress", "bypass"); err != nil {
		t.Fatalf("bypass gates nothing, so a silent vendor holds it: %v", err)
	}
}

func TestCheckWorkerModeRefusesAnUnknownMode(t *testing.T) {
	var unknown *approval.UnknownModeError
	if err := CheckWorkerMode(enforcingGate, "w", "banyan", "nonsense"); !errors.As(err, &unknown) {
		t.Fatalf("unknown mode: got %v, want UnknownModeError", err)
	}
}

func TestCheckWorkerModeReadsAsALocalizedRefusal(t *testing.T) {
	err := CheckWorkerMode(silentGate, "w", "cypress", "ask")
	var keyed localized.Keyed
	if !errors.As(err, &keyed) || keyed.MessageKey() != clitext.SessionModeUnsupported {
		t.Fatalf("refusal must carry the catalogue key: %v", err)
	}
	if params := keyed.MessageParams(); params[clitext.ParamMode] != "ask" || params[clitext.ParamWhy] != "the agent exposes no permission hook" {
		t.Fatalf("refusal params = %v", params)
	}
}

func TestVendorEnforcesReadsTheGrain(t *testing.T) {
	if !VendorEnforces(enforcingGate, "banyan") || VendorEnforces(silentGate, "cypress") {
		t.Fatal("VendorEnforces must follow the grain the resolver reports")
	}
}
