package connectors

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestASendNeedsTheSendGrantAndNeverAWriteGrant(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(
		t,
		Instance{Name: "writer", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessWrite}},
		Instance{Name: "sender", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessSend}},
	)
	refused := Request{Operation: "send", Target: "writer"}
	_, err := service.Run(t.Context(), caller, refused)
	denied, refusedByAccess := errors.AsType[*AccessDeniedError](err)
	if !refusedByAccess || denied.Need != AccessSend || denied.Held != AccessWrite {
		t.Fatalf("a send under a write grant: Run = %v, want the send access refused for the write held", err)
	}
	allowed := Request{Operation: "send", Target: "sender"}
	if _, err := service.Run(t.Context(), caller, allowed); err != nil {
		t.Fatalf("a send under a send grant: Run = %v, want it to run", err)
	}
}

func TestASessionNeverRunsAnAdminOperationEvenWithSendGrant(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(
		t,
		Instance{Name: "sender", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessSend}},
	)
	request := Request{Operation: "purge", Target: "sender", Paths: map[string]string{"path": "Dossier"}}
	if _, err := service.Run(t.Context(), caller, request); !errors.Is(err, ErrOperatorOnly) {
		t.Fatalf("an admin operation for a session: Run = %v, want ErrOperatorOnly", err)
	}
}

func TestASessionNeverGivesAParameterKeptForTheOperatorInACall(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	fake, service := fakeService(
		t,
		Instance{Name: "sender", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessSend}},
	)
	for _, author := range []string{"someone-else", ""} {
		request := Request{Operation: "send", Target: "sender", Values: map[string]string{"author": author}}
		if err := service.Admit(t.Context(), caller, request); !errors.Is(err, ErrOperatorOnlyParam) {
			t.Fatalf("a session signing %q: Admit = %v, want ErrOperatorOnlyParam", author, err)
		}
		if _, err := service.Run(t.Context(), caller, request); !errors.Is(err, ErrOperatorOnlyParam) {
			t.Fatalf("a session signing %q: Run = %v, want ErrOperatorOnlyParam", author, err)
		}
	}
	if ran := fake.Ran(); len(ran) != 0 {
		t.Fatalf("the connector ran %v, want nothing", ran)
	}
}

func TestAWriteGrantNeverRunsAnAdminOperation(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(
		t,
		Instance{Name: "writer", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessWrite}},
	)
	request := Request{Operation: "purge", Target: "writer", Paths: map[string]string{"path": "Dossier"}}
	if _, err := service.Run(t.Context(), caller, request); !errors.Is(err, ErrOperatorOnly) {
		t.Fatalf("an admin operation under a write grant: Run = %v, want ErrOperatorOnly", err)
	}
	if _, grantable := need(contracts.EffectAdmin); grantable {
		t.Fatal("the admin effect has an access level a grant can give")
	}
}

func TestAnEffectOutsideTheTableIsRefusedWithItsOwnReason(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(
		t,
		Instance{Name: "writer", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessWrite}},
	)
	if _, err := service.admitCaller(caller, "writer", contracts.Effect(99)); !errors.Is(err, ErrUnknownEffect) {
		t.Fatalf("an effect the host does not know under a write grant: admitCaller = %v, want ErrUnknownEffect", err)
	}
}
