package state

import (
	"path/filepath"
	"testing"
)

func TestSetTaskDonePersistsAndClears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	must(t, s.SetTaskDone("main", true))
	reloaded, err := LoadState(path)
	must(t, err)
	if got, _ := reloaded.FindSession("main"); !got.TaskDone {
		t.Fatal("TaskDone not persisted after the report was delivered")
	}
	must(t, s.SetTaskDone("main", false))
	reloaded, err = LoadState(path)
	must(t, err)
	if got, _ := reloaded.FindSession("main"); got.TaskDone {
		t.Fatal("TaskDone still set after the mark was cleared")
	}
}
