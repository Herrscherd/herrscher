package state

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

func seedSkillUse(s *State) error {
	if _, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "pdf-fill"}, true); err != nil {
		return err
	}
	return s.SetSkillDefaultUse(SkillActivation{Name: "web"}, true)
}

func TestSkillActivationsForAgentWithSetUseOnlyThatSet(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := seedSkillUse(s); err != nil {
		t.Fatal(err)
	}
	got := s.SkillActivationsFor("builder", "")
	if !slices.Equal(got, []SkillActivation{{Name: "pdf-fill"}}) {
		t.Fatalf("builder activations = %v, want its own set only", got)
	}
}

func TestSkillActivationsForAgentWithoutSetAndNoParentHasNone(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := seedSkillUse(s); err != nil {
		t.Fatal(err)
	}
	if got := s.SkillActivationsFor("writer", ""); len(got) != 0 {
		t.Fatalf("writer activations = %v, want none: an agent without set does not take the default set", got)
	}
}

func TestSkillActivationsForSessionWithoutAgentUsesTheDefaultSet(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := seedSkillUse(s); err != nil {
		t.Fatal(err)
	}
	if got := s.SkillActivationsFor("", ""); !slices.Equal(got, []SkillActivation{{Name: "web"}}) {
		t.Fatalf("session without agent activations = %v, want the default set", got)
	}
}

func TestSkillActivationsForChildInheritsTheParentSet(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := seedSkillUse(s); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "lead", Agent: "builder"})
	addSessionForUse(t, s, Session{Name: "child", Parent: "lead"})
	if got := s.SkillActivationsFor("", "lead"); !slices.Equal(got, []SkillActivation{{Name: "pdf-fill"}}) {
		t.Fatalf("child without agent activations = %v, want the parent's set", got)
	}
	if got := s.SkillActivationsFor("writer", "lead"); !slices.Equal(got, []SkillActivation{{Name: "pdf-fill"}}) {
		t.Fatalf("agent without set under a parent activations = %v, want the parent's set", got)
	}
}

func TestSetSkillAgentUseReplacesTheConditionOfTheSameSkill(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	when, err := NewSkillActivation("pdf-fill", "docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSkillAgentUse("builder", when, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "pdf-fill"}, true); err != nil {
		t.Fatal(err)
	}
	if got := s.SkillActivationsFor("builder", ""); !slices.Equal(got, []SkillActivation{{Name: "pdf-fill"}}) {
		t.Fatalf("builder activations = %v, want one unconditional entry", got)
	}
}

func TestSkillActivationsSurviveAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	activation, err := NewSkillActivation("pdf-fill", "docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetSkillAgentUse("builder", activation, true); err != nil {
		t.Fatal(err)
	}
	reloaded, err := ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.SkillActivationsFor("builder", ""); !slices.Equal(got, []SkillActivation{activation}) {
		t.Fatalf("reloaded activations = %v, want %v", got, activation)
	}
}

func TestNewSkillActivationRefusesAConditionOutsideTheSessionDirectory(t *testing.T) {
	for _, when := range []string{"../docs", "/etc", ".", "docs/[", "a\x00b"} {
		if _, err := NewSkillActivation("pdf-fill", when); !errors.Is(err, ErrSkillCondition) {
			t.Fatalf("condition %q: err = %v, want ErrSkillCondition", when, err)
		}
	}
}

func TestNewSkillActivationKeepsACleanGlobCondition(t *testing.T) {
	got, err := NewSkillActivation(" pdf-fill ", " ./docs/*.md ")
	if err != nil {
		t.Fatal(err)
	}
	if got != (SkillActivation{Name: "pdf-fill", Condition: "docs/*.md"}) {
		t.Fatalf("activation = %+v, want the cleaned glob", got)
	}
}

func TestNewSkillActivationRefusesAnEmptyName(t *testing.T) {
	if _, err := NewSkillActivation("  ", ""); !errors.Is(err, ErrNoSkillName) {
		t.Fatalf("err = %v, want ErrNoSkillName", err)
	}
}

func TestSkillUseMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetSkillAgentUse",
			seed: seedSkillUse,
			mutate: func(s *State) error {
				_, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "web"}, true)
				return err
			},
		},
		{
			name: "SetSkillAgentUseRemove",
			seed: seedSkillUse,
			mutate: func(s *State) error {
				_, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "pdf-fill"}, false)
				return err
			},
		},
		{
			name: "SetSkillDefaultUse",
			seed: seedSkillUse,
			mutate: func(s *State) error {
				return s.SetSkillDefaultUse(SkillActivation{Name: "pdf-fill"}, true)
			},
		},
	})
}

func TestSkillAgentSetEmptiedByRemovalStaysEmptyAndDoesNotInherit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := seedSkillUse(s); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSkillAgentUse("reviewer", SkillActivation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "lead", Agent: "reviewer"})

	emptied, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "pdf-fill"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !emptied {
		t.Fatal("removing the last skill of the builder set reported it as not emptied")
	}
	if got := s.SkillActivationsFor("builder", "lead"); len(got) != 0 {
		t.Fatalf("builder with an emptied set activations = %v, want none, not the parent's", got)
	}
	reloaded, err := ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.SkillActivationsFor("builder", "lead"); len(got) != 0 {
		t.Fatalf("reloaded builder activations = %v, want none, not the parent's", got)
	}
}

func TestSetSkillAgentUseReportsAnEmptiedSetOnlyWhenNoSkillRemains(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := seedSkillUse(s); err != nil {
		t.Fatal(err)
	}
	if emptied, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "web"}, true); err != nil || emptied {
		t.Fatalf("adding a skill = %v, %v; want not emptied", emptied, err)
	}
	if emptied, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "pdf-fill"}, false); err != nil || emptied {
		t.Fatalf("removing one of two skills = %v, %v; want the set still holding web, not emptied", emptied, err)
	}
	if emptied, err := s.SetSkillAgentUse("builder", SkillActivation{Name: "web"}, false); err != nil || !emptied {
		t.Fatalf("removing the last skill = %v, %v; want emptied", emptied, err)
	}
}
