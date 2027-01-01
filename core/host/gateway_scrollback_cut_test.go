package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type scrollbackControl struct {
	gateway.SessionControl
}

func (scrollbackControl) Scrollback(string) []gateway.ScrollbackLine {
	return []gateway.ScrollbackLine{{}}
}

func TestAGatewayCutFromTheSessionsReceivesNoScrollback(t *testing.T) {
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		return os.WriteFile(name, data, perm)
	})
	control := switchedControl{SessionControl: scrollbackControl{}, kind: "chat", store: store}

	if err := store.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}
	if got := control.Scrollback("alpha"); len(got) != 0 {
		t.Fatalf("scrollback of a cut gateway = %d lines, want none", len(got))
	}

	if err := store.ChangeGatewayEnabled("chat", true); err != nil {
		t.Fatal(err)
	}
	if got := control.Scrollback("alpha"); len(got) != 1 {
		t.Fatalf("scrollback after switching on = %d lines, want 1", len(got))
	}
}
