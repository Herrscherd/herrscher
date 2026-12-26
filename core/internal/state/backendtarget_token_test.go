package state

import (
	"path/filepath"
	"testing"
)

func TestSetBackendTargetKeepsTheConversationWithinTheVendor(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main", Vendor: "v1", Cmd: "v1 --model a", ModelID: "a", ResumeToken: "tok", InterruptedTurn: "turn-1"}, nil))

	if ok, err := s.SetBackendTarget("main", "v1", "v1 --model b", "b"); !ok || err != nil {
		t.Fatalf("SetBackendTarget = %v, %v", ok, err)
	}
	got, _ := s.FindSession("main")
	if got.ResumeToken != "tok" || got.InterruptedTurn != "turn-1" {
		t.Fatalf("same vendor cleared the conversation: token %q, mark %q", got.ResumeToken, got.InterruptedTurn)
	}
	if got.ModelID != "b" || got.Cmd != "v1 --model b" {
		t.Fatalf("model not applied: model %q, cmd %q", got.ModelID, got.Cmd)
	}
}

func TestSetBackendTargetClearsTheConversationWhenTheVendorChanges(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "main", Vendor: "v1", Cmd: "v1", ModelID: "a", ResumeToken: "tok", InterruptedTurn: "turn-1"}, nil))

	if ok, err := s.SetBackendTarget("main", "v2", "v2", "b"); !ok || err != nil {
		t.Fatalf("SetBackendTarget = %v, %v", ok, err)
	}
	got, _ := s.FindSession("main")
	if got.ResumeToken != "" || got.InterruptedTurn != "" {
		t.Fatalf("a vendor change kept the conversation: token %q, mark %q", got.ResumeToken, got.InterruptedTurn)
	}
}
