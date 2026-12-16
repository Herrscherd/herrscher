package state

import (
	"path/filepath"
	"testing"
)

func TestApplyDefaultsSeedsEmptyFields(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	s.ApplyDefaults(&HomeRef{ID: "h1", Type: "category"}, "/ws", "/src")
	if s.Home.ID != "h1" || s.Home.Type != "category" {
		t.Errorf("home = %+v", s.Home)
	}
	if s.Workspace != "/ws" {
		t.Errorf("workspace = %q", s.Workspace)
	}
	if s.Source != "/src" {
		t.Errorf("source = %q", s.Source)
	}
}

func TestApplyDefaultsDoesNotOverrideSetFields(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	s.Home = HomeRef{ID: "live", Type: "forum"}
	s.Workspace = "/live/ws"
	s.Source = "/live/src"
	s.ApplyDefaults(&HomeRef{ID: "cfg"}, "/cfg/ws", "/cfg/src")
	if s.Home.ID != "live" || s.Workspace != "/live/ws" || s.Source != "/live/src" {
		t.Fatalf("config wrongly overrode live state: %+v ws=%q src=%q", s.Home, s.Workspace, s.Source)
	}
}

func TestApplyDefaultsDoesNotPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	s.ApplyDefaults(&HomeRef{ID: "h1"}, "/ws", "/src")
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Home.ID != "" || reloaded.Workspace != "" || reloaded.Source != "" {
		t.Fatalf("ApplyDefaults must not persist; reloaded = %+v ws=%q src=%q",
			reloaded.Home, reloaded.Workspace, reloaded.Source)
	}
}

func TestApplyDefaultsSeedsTerminalHomeWhenNoHomeIsSet(t *testing.T) {
	for _, home := range []*HomeRef{nil, {ID: ""}} {
		s := NewState(filepath.Join(t.TempDir(), "state.json"))
		s.ApplyDefaults(home, "", "")
		if s.Home != TerminalHome() {
			t.Errorf("home = %+v, want the terminal home", s.Home)
		}
	}
}

func TestApplyDefaultsKeepsConfiguredHomeOverTerminal(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	s.ApplyDefaults(&HomeRef{ID: "h1", Type: HomeCategory}, "", "")
	if s.Home.ID != "h1" || s.Home.Type != HomeCategory {
		t.Errorf("home = %+v, want the configured category", s.Home)
	}
}

func TestHomeKindsDeclareTheirCapabilities(t *testing.T) {
	cases := map[string]HomeKind{
		HomeCategory: {chatGateway: true, channelsUnder: true, canBeHome: true},
		HomeForum:    {chatGateway: true, forumPosts: true, canBeHome: true},
		HomeTerminal: {channelsUnder: true},
		"":           {},
		"inconnu":    {},
	}
	for kind, want := range cases {
		if got := KindOfHome(kind); got != want {
			t.Errorf("KindOfHome(%q) = %+v, want %+v", kind, got, want)
		}
	}
}
