package manager

import "testing"

func TestEveryManagerCommandIsDeclared(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "category")
	commands := h.Commands()
	if len(commands) == 0 {
		t.Fatal("the manager declares no command")
	}
	for _, cmd := range commands {
		if len(cmd.Path) == 0 || cmd.Run == nil {
			t.Fatalf("command %v is not fully declared", cmd.Path)
		}
	}
}
