package host

import "testing"

func TestWorktreeFacadeRoutesOnlyLifecycleSubcommands(t *testing.T) {
	facade := []string{"create", "pre-existing", "remove", "move", "materialize"}
	for _, sub := range facade {
		if !IsWorktreeFacadeSub(sub) {
			t.Fatalf("IsWorktreeFacadeSub(%q) = false, want true", sub)
		}
	}
	registry := []string{"list", "branches", "", "--help", "unknown"}
	for _, sub := range registry {
		if IsWorktreeFacadeSub(sub) {
			t.Fatalf("IsWorktreeFacadeSub(%q) = true, want false (served by the registry)", sub)
		}
	}
}
