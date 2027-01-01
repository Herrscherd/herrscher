package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type recordingControl struct {
	gateway.SessionControl

	reached int
}

func (c *recordingControl) Dispatch(context.Context, []string) (contracts.Result, error) {
	c.reached++
	return contracts.Result{}, nil
}

func (c *recordingControl) Submit(string, gateway.Inbound) bool {
	c.reached++
	return true
}

func (c *recordingControl) Send(context.Context, string, gateway.Inbound) error {
	c.reached++
	return nil
}

func (c *recordingControl) Pick(string, string) bool {
	c.reached++
	return true
}

func setInput(kind, enabled string) command.Input {
	return command.Input{Args: map[string]string{paramSetName: kind, paramSetEnabled: enabled}}
}

func TestGatewaySetSwitchesTheRowOffAndBackOn(t *testing.T) {
	family := placedFamily(t, "chat")
	if _, err := family.setRun(operatorContext(), setInput("chat", placeOff)); err != nil {
		t.Fatal(err)
	}
	if rowNamed(t, listingOf(operatorContext(), t, family), "chat").Enabled {
		t.Fatal("the row of a switched-off gateway still says enabled")
	}
	if _, err := family.setRun(operatorContext(), setInput("chat", placeOn)); err != nil {
		t.Fatal(err)
	}
	if !rowNamed(t, listingOf(operatorContext(), t, family), "chat").Enabled {
		t.Fatal("the row of a switched-on gateway says disabled")
	}
}

func TestGatewaySetRefusesAnUnpluggedGatewayAndWritesNothing(t *testing.T) {
	family := placedFamily(t, "chat")
	if _, err := family.setRun(operatorContext(), setInput("ghost", placeOff)); err == nil {
		t.Fatal("a gateway that is not plugged was switched")
	}
	if !family.store.GatewayEnabled("ghost") || !family.store.GatewayEnabled("chat") {
		t.Fatal("a refused switch changed a gateway")
	}
}

func TestGatewaySetRefusesAValueThatIsNotOnOrOffAndWritesNothing(t *testing.T) {
	family := placedFamily(t, "chat")
	if _, err := family.setRun(operatorContext(), setInput("chat", "maybe")); err == nil {
		t.Fatal("a value that is neither on nor off was accepted")
	}
	if !family.store.GatewayEnabled("chat") {
		t.Fatal("a refused value switched the gateway off")
	}
}

func TestASwitchedOffGatewayCommandsAndSpeaksNothing(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}
	inner := &recordingControl{}
	control := switchedControl{SessionControl: inner, kind: "chat", store: store}
	if _, err := control.Dispatch(t.Context(), []string{"session", "list"}); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("dispatch error = %v, want the silent refusal", err)
	}
	if control.Submit("alpha", gateway.Inbound{}) || control.Pick("alpha", "once") {
		t.Fatal("a switched-off gateway was answered true")
	}
	if err := control.Send(t.Context(), "alpha", gateway.Inbound{}); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("send error = %v, want the silent refusal", err)
	}
	if inner.reached != 0 {
		t.Fatalf("the hub was reached %d times through a switched-off gateway", inner.reached)
	}
}

func TestASwitchedOnGatewayCommandsThroughTheHub(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	inner := &recordingControl{}
	control := switchedControl{SessionControl: inner, kind: "chat", store: store}
	if !control.Submit("alpha", gateway.Inbound{}) || !control.Pick("alpha", "once") {
		t.Fatal("a switched-on gateway was refused")
	}
	if inner.reached != 2 {
		t.Fatalf("the hub was reached %d times, want 2", inner.reached)
	}
}

func TestANewSessionOpensWithoutASwitchedOffDefault(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}
	if got := switchedOnSurfaces(store, []string{"chat", "relay"}); len(got) != 1 || got[0] != "relay" {
		t.Fatalf("surfaces of a new session = %v, want only relay", got)
	}
}
