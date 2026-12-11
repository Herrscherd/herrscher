package state

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionModelIDRoundTrips(t *testing.T) {
	b, err := json.Marshal(Session{Name: "s", ModelID: "banyan-opal-5"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"modelId":"banyan-opal-5"`) {
		t.Fatalf("ModelID missing from JSON: %s", b)
	}
	var back Session
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.ModelID != "banyan-opal-5" {
		t.Fatalf("ModelID = %q after round-trip", back.ModelID)
	}
}

func TestSessionModelIDOmittedWhenEmpty(t *testing.T) {
	b, err := json.Marshal(Session{Name: "s"})
	must(t, err)
	if strings.Contains(string(b), "modelId") {
		t.Fatalf("empty ModelID was serialized: %s", b)
	}
}

func TestSessionModelIDAbsentInLegacyStateFile(t *testing.T) {
	const legacy = `{"name":"s","vendor":"banyan","cmd":"banyan","resumeToken":"tok-1"}`
	var sess Session
	if err := json.Unmarshal([]byte(legacy), &sess); err != nil {
		t.Fatalf("unmarshal legacy state.json: %v", err)
	}
	if sess.ModelID != "" {
		t.Fatalf("ModelID = %q, want empty for a pre-catalog state.json", sess.ModelID)
	}
	if sess.Name != "s" || sess.Vendor != "banyan" || sess.Cmd != "banyan" || sess.ResumeToken != "tok-1" {
		t.Fatalf("other fields not preserved: %+v", sess)
	}
}

func TestSetBackendTargetWritesModelID(t *testing.T) {
	s, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	s.Sessions = []Session{{Name: "s", Vendor: "banyan", Cmd: "banyan", ResumeToken: "old"}}
	if _, err := s.SetBackendTarget("s", "cedar", "cedar --model gum-5.5", "gum-5.5"); err != nil {
		t.Fatalf("SetBackendTarget: %v", err)
	}
	got := s.Sessions[0]
	if got.ModelID != "gum-5.5" {
		t.Errorf("ModelID = %q, want gum-5.5", got.ModelID)
	}
	if got.Vendor != "cedar" || got.Cmd != "cedar --model gum-5.5" {
		t.Errorf("vendor/cmd not rewritten: %+v", got)
	}
	if got.ResumeToken != "" {
		t.Errorf("resume token survived a backend switch: %q", got.ResumeToken)
	}
}
