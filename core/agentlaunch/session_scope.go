package agentlaunch

import (
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/scope"
)

// ProjectGoverned reports whether project, read from the state file at statePath, has members.
func ProjectGoverned(statePath, project string) (bool, error) {
	if statePath == "" || project == "" {
		return false, nil
	}
	store, err := state.ReadState(statePath)
	if err != nil {
		return false, err
	}
	return store.ProjectGoverned(project), nil
}

// SessionMayPin reports whether the session in the state file at statePath may be moved to project.
func SessionMayPin(statePath, session, project string) (bool, error) {
	if statePath == "" || session == "" || project == "" {
		return true, nil
	}
	store, err := state.ReadState(statePath)
	if err != nil {
		return false, err
	}
	return store.SessionMayPinProject(session, project), nil
}

// LearnedSkillsDefault returns what the state file at statePath chooses for the learned skills of every session.
func LearnedSkillsDefault(statePath string) (scope.LearnedSkills, error) {
	if statePath == "" {
		return scope.LearnedSkills{}, nil
	}
	store, err := state.ReadState(statePath)
	if err != nil {
		return scope.LearnedSkills{}, err
	}
	return LearnedSkillsOf(store), nil
}

// LearnedSkillsOf returns what store chooses for the learned skills of every session.
func LearnedSkillsOf(store *state.State) scope.LearnedSkills {
	chosen := store.ExecutionDefaults().LearnedSkills
	return scope.LearnedSkills{Chosen: chosen != "", Enabled: chosen == approval.SwitchOn}
}
