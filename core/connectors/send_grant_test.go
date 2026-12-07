package connectors

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestASendNeedsTheSendGrantAndNeverAWriteGrant(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t,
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
	_, service := fakeService(t,
		Instance{Name: "sender", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessSend}},
	)
	request := Request{Operation: "purge", Target: "sender", Paths: map[string]string{"path": "Dossier"}}
	if _, err := service.Run(t.Context(), caller, request); !errors.Is(err, ErrOperatorOnly) {
		t.Fatalf("an admin operation for a session: Run = %v, want ErrOperatorOnly", err)
	}
}
