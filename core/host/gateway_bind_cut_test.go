package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestAGatewayIsBoundThroughItsSwitchAndGetsNothingWhileCut(t *testing.T) {
	store := noticeState(t)
	chatGateway := &bindingGateway{kindGateway: kindGateway{kind: "chat"}}
	bindSessionControl([]Deps{{Gateway: chatGateway}}, &hub{st: store})
	if chatGateway.bound == nil {
		t.Fatal("the gateway was not bound to a session control")
	}
	if err := store.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}

	if _, err := chatGateway.bound.Dispatch(t.Context(), nil); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("dispatch of a cut gateway = %v, want ErrStaySilent", err)
	}
	if chatGateway.bound.Interrupt("alpha") {
		t.Fatal("a cut gateway interrupted a session")
	}
}
