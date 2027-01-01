package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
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

func cutReadState(t *testing.T, save func(name string, data []byte, perm os.FileMode) error) *State {
	t.Helper()
	s := NewStateWith(filepath.Join(t.TempDir(), "state.json"), save)
	if err := s.AddSessionInSlot(Session{
		Name:      "alpha",
		ChannelID: "HOME",
		Gateways:  []string{"chat", "relay"},
		Salons:    map[string]string{"chat": "S1", "relay": "S2"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	for _, cursor := range []struct{ gateway, channel, message string }{{"chat", "S1", "m5"}, {"relay", "S2", "r9"}} {
		if ok, err := s.SetReadCursor("alpha", cursor.gateway, cursor.channel, cursor.message); err != nil || !ok {
			t.Fatalf("seeding %s: %v, %v", cursor.gateway, ok, err)
		}
	}
	return s
}

func TestSwitchingAGatewayBackOnForgetsTheReadCursorOfItsSalonsOnly(t *testing.T) {
	s := cutReadState(t, nil)
	for _, enabled := range []bool{false, true} {
		if err := s.ChangeGatewayEnabled("chat", enabled); err != nil {
			t.Fatal(err)
		}
	}
	if message, found := s.ReadCursor("alpha", "chat", "S1"); found {
		t.Fatalf("chat cursor after the switch back on = %q, want none so the salon resumes at the latest message", message)
	}
	if message, found := s.ReadCursor("alpha", "relay", "S2"); !found || message != "r9" {
		t.Fatalf("relay cursor = %q (found %v), want r9 kept: its gateway was never cut", message, found)
	}
}

func TestSwitchingBackOnKeepsTheReadCursorsWhenTheSaveFails(t *testing.T) {
	saving := true
	s := cutReadState(t, func(name string, data []byte, perm os.FileMode) error {
		if !saving {
			return errSave
		}
		return atomicfile.Write(name, data, perm)
	})
	if err := s.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}
	saving = false
	if err := s.ChangeGatewayEnabled("chat", true); !errors.Is(err, errSave) {
		t.Fatalf("switch back on with a failing save = %v, want the save error", err)
	}
	if s.GatewayEnabled("chat") {
		t.Fatal("chat is on although its switch could not be saved")
	}
	if message, found := s.ReadCursor("alpha", "chat", "S1"); !found || message != "m5" {
		t.Fatalf("chat cursor after a failed switch = %q (found %v), want m5 kept", message, found)
	}
}
