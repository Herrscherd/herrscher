package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreCreateDeferredToolsIsOffByDefault(t *testing.T) {
	s := NewStore(t.TempDir())
	created, err := s.Create(CreateSpec{Name: "plain"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := os.Stat(filepath.Join(created.Home, deferredToolsFile)); !os.IsNotExist(err) {
		t.Fatalf("deferred-tools file written by default: %v", err)
	}
	got, ok := s.Get("plain")
	if !ok || got.DeferredTools {
		t.Fatalf("DeferredTools = %v after a plain create, want false", got.DeferredTools)
	}
}

func TestStoreCreateDeferredToolsWritesTheSwitch(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "lazy", DeferredTools: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, ok := s.Get("lazy")
	if !ok || !got.DeferredTools {
		t.Fatalf("DeferredTools = %v after a create with the switch, want true", got.DeferredTools)
	}
}

func TestStoreSetDeferredToolsTogglesTheSwitch(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "lazy"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.SetDeferredTools("lazy", true); err != nil {
		t.Fatalf("turn on: %v", err)
	}
	if got, _ := s.Get("lazy"); !got.DeferredTools {
		t.Fatal("DeferredTools = false after turning it on")
	}
	if err := s.SetDeferredTools("lazy", false); err != nil {
		t.Fatalf("turn off: %v", err)
	}
	if got, _ := s.Get("lazy"); got.DeferredTools {
		t.Fatal("DeferredTools = true after turning it off")
	}
	if err := s.SetDeferredTools("lazy", false); err != nil {
		t.Fatalf("turn off twice: %v", err)
	}
}

func TestStoreSetDeferredToolsRefusesAnUnknownAgent(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.SetDeferredTools("ghost", true); err == nil {
		t.Fatal("turning on an agent that does not exist succeeded")
	}
	if _, ok := s.Get("ghost"); ok {
		t.Fatal("SetDeferredTools created the agent home")
	}
}
