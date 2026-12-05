package state

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestMCPPendingIsOnDiskBeforeTheChangeAndClearedAfter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	if err := st.MarkMCPPending([]string{"s1", "s2"}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.MCPPendingSessions(); !slices.Equal(got, []string{"s1", "s2"}) {
		t.Fatalf("pending sessions after a restart = %v, want s1 and s2", got)
	}
	if err = st.ClearMCPPending(); err != nil {
		t.Fatal(err)
	}
	reloaded, err = ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.MCPPendingSessions(); len(got) != 0 {
		t.Fatalf("pending sessions after the clear = %v, want none", got)
	}
}
