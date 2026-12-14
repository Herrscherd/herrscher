package agent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func newProfileStore(t *testing.T, names ...string) *Store {
	t.Helper()
	s := NewStore(t.TempDir())
	for _, name := range names {
		if _, err := s.Create(CreateSpec{Name: name, Soul: "P"}); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	return s
}

func TestStoreProfileFieldsRoundTrip(t *testing.T) {
	s := newProfileStore(t, "rin")
	steps := []func() error{
		func() error { return s.SetDescription("rin", "  Reviews diffs  ") },
		func() error { return s.SetColor("rin", "#A1b2C3") },
		func() error { return s.SetAvatar("rin", "🦊") },
		func() error { return s.SetLanguage("rin", "fr") },
		func() error { return s.SetTags("rin", []string{"role:reviewer", "review"}) },
		func() error { return s.SetModel("rin", "gum-5.6") },
		func() error { return s.SetHost("rin", "vps-1") },
		func() error { return s.SetAccount("rin", "work") },
		func() error { return s.SetAccountFallback("rin", SwitchOff) },
	}
	for i, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	got, ok := s.Get("rin")
	if !ok {
		t.Fatal("get after writes")
	}
	if got.Description != "Reviews diffs" || got.Color != "#A1b2C3" || got.Avatar != "🦊" || got.Language != "fr" {
		t.Fatalf("appearance round-trip: %+v", got)
	}
	if !slices.Equal(got.Tags, []string{"role:reviewer", "review"}) || got.Model != "gum-5.6" || got.Host != "vps-1" || got.Account != "work" {
		t.Fatalf("engine round-trip: %+v", got)
	}
	if got.AccountFallback != SwitchOff {
		t.Fatalf("account fallback = %v, want off", got.AccountFallback)
	}
}

func TestStoreProfileClearingAFieldRemovesIt(t *testing.T) {
	s := newProfileStore(t, "rin")
	if err := s.SetModel("rin", "gum-5.6"); err != nil {
		t.Fatalf("set model: %v", err)
	}
	if err := s.SetModel("rin", ""); err != nil {
		t.Fatalf("clear model: %v", err)
	}
	if got, _ := s.Get("rin"); got.Model != "" {
		t.Fatalf("model after clear = %q", got.Model)
	}
	if err := s.SetAccountFallback("rin", SwitchOn); err != nil {
		t.Fatalf("set fallback: %v", err)
	}
	if err := s.SetAccountFallback("rin", SwitchInherit); err != nil {
		t.Fatalf("inherit fallback: %v", err)
	}
	if got, _ := s.Get("rin"); got.AccountFallback != SwitchInherit {
		t.Fatalf("fallback after inherit = %v", got.AccountFallback)
	}
}

func TestStoreProfileRefusesBadValuesBeforeWriting(t *testing.T) {
	cases := map[string]func(s *Store) error{
		"color":       func(s *Store) error { return s.SetColor("rin", "red") },
		"avatar":      func(s *Store) error { return s.SetAvatar("rin", "two words") },
		"description": func(s *Store) error { return s.SetDescription("rin", "line\nbreak") },
		"language":    func(s *Store) error { return s.SetLanguage("rin", "xx-nowhere") },
		"model":       func(s *Store) error { return s.SetModel("rin", "gum 5.6") },
		"host":        func(s *Store) error { return s.SetHost("rin", "vps 1") },
		"account":     func(s *Store) error { return s.SetAccount("rin", "a b") },
		"tag":         func(s *Store) error { return s.SetTags("rin", []string{"a,b"}) },
		"fallback":    func(s *Store) error { return s.SetAccountFallback("rin", SwitchUnknown) },
		"memory":      func(s *Store) error { return s.SetMemoryBudget("rin", MemoryBudget{RecallTokens: -1}) },
		"skills":      func(s *Store) error { return s.SetSkillsBudget("rin", SkillsBudget{MenuTokens: -1}) },
	}
	for name, write := range cases {
		s := newProfileStore(t, "rin")
		var profileErr *ProfileValueError
		if err := write(s); !errors.As(err, &profileErr) {
			t.Fatalf("%s: err = %v, want ProfileValueError", name, err)
		}
		if got, _ := s.Get("rin"); got.Color != "" || got.Avatar != "" || got.Description != "" || got.Language != "" || got.Model != "" || got.Host != "" || got.Account != "" || len(got.Tags) != 0 || got.AccountFallback != SwitchInherit {
			t.Fatalf("%s: a refused value left a field behind: %+v", name, got)
		}
	}
}

func TestStoreProfileWritesRefuseAnUnknownAgent(t *testing.T) {
	s := newProfileStore(t)
	var notFound *NotFoundError
	if err := s.SetColor("ghost", "#000000"); !errors.As(err, &notFound) {
		t.Fatalf("set color on absent agent = %v, want NotFoundError", err)
	}
	if _, err := os.Stat(filepath.Join(s.root, "ghost")); !os.IsNotExist(err) {
		t.Fatalf("a write created the absent agent home: %v", err)
	}
}

func TestStoreRenameMovesTheHomeAndTheDefaultFollows(t *testing.T) {
	s := newProfileStore(t, "rin")
	if err := s.SetDefault("rin"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if err := s.Rename("rin", "ren"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, ok := s.Get("rin"); ok {
		t.Fatal("old name still resolves")
	}
	if _, ok := s.Get("ren"); !ok {
		t.Fatal("new name does not resolve")
	}
	if soul, err := s.Soul("ren"); err != nil || soul != "P" {
		t.Fatalf("soul after rename = %q, %v", soul, err)
	}
	if name, err := s.Default(); err != nil || name != "ren" {
		t.Fatalf("default after rename = %q, %v; want ren", name, err)
	}
}

func TestStoreRenameRefusesATakenName(t *testing.T) {
	s := newProfileStore(t, "rin", "ren")
	var exists *ExistsError
	if err := s.Rename("rin", "ren"); !errors.As(err, &exists) {
		t.Fatalf("rename onto a taken name = %v, want ExistsError", err)
	}
	if _, ok := s.Get("rin"); !ok {
		t.Fatal("refused rename moved the source")
	}
}

func TestStoreDeleteRemovesTheHomeAndClearsTheDefault(t *testing.T) {
	s := newProfileStore(t, "rin", "ren")
	if err := s.SetDefault("rin"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if err := s.Delete("rin"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := s.Get("rin"); ok {
		t.Fatal("deleted agent still resolves")
	}
	if name, err := s.Default(); err != nil || name != "" {
		t.Fatalf("default after deleting it = %q, %v; want empty", name, err)
	}
}

func TestStoreDefaultNeedsAnExistingAgentAndClears(t *testing.T) {
	s := newProfileStore(t, "rin")
	var notFound *NotFoundError
	if err := s.SetDefault("ghost"); !errors.As(err, &notFound) {
		t.Fatalf("default on absent agent = %v, want NotFoundError", err)
	}
	if err := s.SetDefault("rin"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if err := s.SetDefault(""); err != nil {
		t.Fatalf("clear default: %v", err)
	}
	if name, err := s.Default(); err != nil || name != "" {
		t.Fatalf("default after clear = %q, %v", name, err)
	}
}

func TestStoreBudgetsRoundTrip(t *testing.T) {
	s := newProfileStore(t, "rin")
	if err := s.SetMemoryBudget("rin", MemoryBudget{RecallTokens: 800}); err != nil {
		t.Fatalf("set memory: %v", err)
	}
	if err := s.SetSkillsBudget("rin", SkillsBudget{MenuTokens: 300, ExpansionTokens: 1200}); err != nil {
		t.Fatalf("set skills: %v", err)
	}
	memory, err := s.MemoryBudget("rin")
	if err != nil || memory.RecallTokens != 800 {
		t.Fatalf("memory budget = %+v, %v", memory, err)
	}
	skills, err := s.SkillsBudget("rin")
	if err != nil || skills.MenuTokens != 300 || skills.ExpansionTokens != 1200 {
		t.Fatalf("skills budget = %+v, %v", skills, err)
	}
}

func TestParseAccountFallbackReadsInheritAndRefusesOthers(t *testing.T) {
	cases := map[string]Switch{"": SwitchInherit, "inherit": SwitchInherit, "on": SwitchOn}
	for text, want := range cases {
		got, err := ParseAccountFallback(text)
		if err != nil || got != want {
			t.Fatalf("ParseAccountFallback(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	var profileErr *ProfileValueError
	if _, err := ParseAccountFallback("maybe"); !errors.As(err, &profileErr) {
		t.Fatalf("ParseAccountFallback(maybe) = %v, want ProfileValueError", err)
	}
}

func TestSetLanguageStoresTheCanonicalTagForAHumanSpelling(t *testing.T) {
	for _, raw := range []string{"FR", "fr_FR", "fr_FR.UTF-8"} {
		s := newProfileStore(t, "rin")
		if err := s.SetLanguage("rin", raw); err != nil {
			t.Fatalf("SetLanguage(%q): %v", raw, err)
		}
		agent, _ := s.Get("rin")
		if agent.Language != "fr" {
			t.Fatalf("SetLanguage(%q) stored %q, want the canonical fr", raw, agent.Language)
		}
	}
}
