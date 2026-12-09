package connectors

import (
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAnAgentHoldsExactlyTheLevelsAtOrBelowItsGrantOnARepository(t *testing.T) {
	held := []Access{AccessNone, AccessRead, AccessWrite, AccessSend}
	asked := []contracts.Effect{contracts.EffectRead, contracts.EffectWrite, contracts.EffectSend, contracts.EffectAdmin}
	for _, grant := range held {
		for _, effect := range asked {
			t.Run(fmt.Sprintf("grant=%s/effect=%v", grant, effect), func(t *testing.T) {
				requireAgentLevel(t, grant, effect)
			})
		}
	}
}

func requireAgentLevel(t *testing.T, grant Access, effect contracts.Effect) {
	t.Helper()
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": grant}))

	_, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", effect)

	if effect == contracts.EffectAdmin {
		if !errors.Is(err, ErrOperatorOnly) {
			t.Fatalf("admin effect for an agent = %v, want ErrOperatorOnly", err)
		}
		return
	}
	required, _ := need(effect)
	if grant.Allows(required) {
		if err != nil {
			t.Fatalf("grant %s, effect %v: AdmitRepository = %v, want admitted", grant, effect, err)
		}
		return
	}
	if !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("grant %s, effect %v: AdmitRepository = %v, want ErrRepositoryRefused", grant, effect, err)
	}
}
