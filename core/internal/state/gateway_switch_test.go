package state

import (
	"path/filepath"
	"testing"
)

func TestAGatewayIsOnUntilItIsSwitchedOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if !s.GatewayEnabled("chat") {
		t.Fatal("a gateway nobody switched is off")
	}
	if err := s.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}
	if s.GatewayEnabled("chat") || !s.GatewayEnabled("relay") {
		t.Fatal("switching chat off changed another gateway or left chat on")
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.GatewayEnabled("chat") {
		t.Fatal("the switch is not saved: chat is back on after a reload")
	}
}

func TestSwitchingAGatewayOnAgainRemovesTheCut(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, enabled := range []bool{false, true} {
		if err := s.ChangeGatewayEnabled("chat", enabled); err != nil {
			t.Fatal(err)
		}
	}
	if !s.GatewayEnabled("chat") || len(s.GatewaysOff) != 0 {
		t.Fatalf("chat on = %v, cuts = %v, want on and no cut left", s.GatewayEnabled("chat"), s.GatewaysOff)
	}
}
