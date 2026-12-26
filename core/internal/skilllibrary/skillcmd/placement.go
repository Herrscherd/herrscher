package skillcmd

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

type copyView struct {
	Name  string `json:"name"`
	Root  string `json:"root"`
	Path  string `json:"path"`
	State string `json:"state"`
	key   clitext.Key
	cause string
}

type setView struct {
	Agent     string `json:"agent,omitempty"`
	Condition string `json:"condition,omitempty"`
}

func setViews(uses []skilllibrary.SkillUse) []setView {
	views := make([]setView, 0, len(uses))
	for _, use := range uses {
		views = append(views, setView{Agent: use.Agent, Condition: use.Condition})
	}
	return views
}

func copyViews(found []skilllibrary.FoundCopy, name string) []copyView {
	var views []copyView
	for _, copied := range found {
		if copied.Name == name {
			views = append(views, copyViewOf(copied))
		}
	}
	return views
}

func copyViewOf(copied skilllibrary.FoundCopy) copyView {
	view := copyView{Name: copied.Name, Root: copied.Root, Path: copied.Dir}
	if copied.Err != nil {
		view.State, view.key, view.cause = "unreadable", clitext.HostSkillImportUnreadable, copied.Err.Error()
		return view
	}
	view.State, view.key = importStateOf(copied.State)
	return view
}

func (c commands) copyText(lang i18n.Language, copied copyView) string {
	texts := c.Messages.For(lang)
	state := texts.Text(copied.key, clitext.Printable(clitext.Params{clitext.ParamReason: copied.cause}))
	params := clitext.Printable(clitext.Params{clitext.ParamRoot: copied.Root})
	params[clitext.ParamState] = state
	return texts.Text(clitext.HostSkillLibCopy, params)
}

func (c commands) useText(lang i18n.Language, use setView) string {
	texts := c.Messages.For(lang)
	who := texts.Text(clitext.HostSkillLibUseDefault, nil)
	if use.Agent != "" {
		who = texts.Text(clitext.HostSkillLibUseAgent, clitext.Printable(clitext.Params{clitext.ParamAgent: use.Agent}))
	}
	when := texts.Text(clitext.HostSkillLibUseAlways, nil)
	if use.Condition != "" {
		when = texts.Text(clitext.HostSkillLibUseWhen, clitext.Printable(clitext.Params{clitext.ParamWhen: use.Condition}))
	}
	return who + ", " + when
}

func reasonKey(reason skilllibrary.Reason) (clitext.Key, bool) {
	switch reason {
	case skilllibrary.ReasonActive:
		return clitext.HostSkillReasonActive, true
	case skilllibrary.ReasonNotActivated:
		return clitext.HostSkillReasonNotActivated, true
	case skilllibrary.ReasonConditionUnmet:
		return clitext.HostSkillReasonConditionUnmet, true
	case skilllibrary.ReasonUnreadable:
		return clitext.HostSkillReasonUnreadable, true
	case skilllibrary.ReasonNotVisible:
		return clitext.HostSkillReasonNotVisible, true
	case skilllibrary.ReasonConditionUnknown:
		return clitext.HostSkillReasonConditionUnknown, true
	}
	return "", false
}

type reasonFields struct {
	reason skilllibrary.Reason
	Reason string `json:"reason,omitempty"`
	Cause  string `json:"cause,omitempty"`
}

type editView struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func standingFields(standing skilllibrary.Standing) reasonFields {
	fields := reasonFields{reason: standing.Reason, Reason: reasonName(standing.Reason)}
	if standing.Cause != nil {
		fields.Cause = standing.Cause.Error()
	}
	return fields
}

func reasonName(reason skilllibrary.Reason) string {
	switch reason {
	case skilllibrary.ReasonActive:
		return "active"
	case skilllibrary.ReasonNotActivated:
		return "not_activated"
	case skilllibrary.ReasonConditionUnmet:
		return "condition_unmet"
	case skilllibrary.ReasonUnreadable:
		return "unreadable"
	case skilllibrary.ReasonNotVisible:
		return "not_visible"
	case skilllibrary.ReasonConditionUnknown:
		return "condition_unknown"
	}
	return ""
}

func (c commands) reasonText(lang i18n.Language, fields reasonFields) string {
	key, ok := reasonKey(fields.reason)
	if !ok {
		return ""
	}
	var params clitext.Params
	if fields.reason == skilllibrary.ReasonConditionUnknown {
		params = clitext.Params{clitext.ParamReason: fields.Cause}
	}
	return c.Messages.For(lang).Text(key, clitext.Printable(params))
}

func standingsByName(standings []skilllibrary.Standing) map[string]skilllibrary.Standing {
	byName := make(map[string]skilllibrary.Standing, len(standings))
	for _, standing := range standings {
		byName[standing.Name] = standing
	}
	return byName
}

func editViews(edits []skilllibrary.ProjectionEdit, name string) []editView {
	var views []editView
	for _, edit := range edits {
		if !edit.Kept && edit.Name == name {
			views = append(views, editView{Name: edit.Name, Path: edit.Path})
		}
	}
	return views
}

func keptViews(edits []skilllibrary.ProjectionEdit) []editView {
	var views []editView
	for _, edit := range edits {
		if edit.Kept {
			views = append(views, editView{Name: edit.Name, Path: edit.Path})
		}
	}
	return views
}

func (c commands) editText(lang i18n.Language, edit editView) string {
	return c.Messages.For(lang).Text(clitext.HostSkillLibCopyEdited, clitext.Printable(clitext.Params{clitext.ParamName: edit.Name, clitext.ParamPath: edit.Path}))
}

func (c commands) keptText(lang i18n.Language, path string) string {
	return c.Messages.For(lang).Text(clitext.HostSkillLibCopyKept, clitext.Printable(clitext.Params{clitext.ParamPath: path}))
}

func (c commands) sessionSkills(actor authz.Actor, session string) (skilllibrary.SessionSkills, error) {
	if !actor.IsLocal() {
		return skilllibrary.SessionSkills{}, c.failure(nil, clitext.HostFaultSkillSessionLocal, nil)
	}
	skills, known, err := c.Sessions.SessionSkills(session)
	if err != nil {
		return skilllibrary.SessionSkills{}, c.storageFault(session, err)
	}
	if !known {
		return skilllibrary.SessionSkills{}, c.failure(nil, clitext.HostFaultSkillSessionUnknown, clitext.Params{clitext.ParamName: session})
	}
	return skills, nil
}

func (c commands) sessionFrom(actor authz.Actor, input contracts.Input) (*skilllibrary.SessionSkills, error) {
	session := input.Get(paramSession)
	if session == "" {
		return nil, nil
	}
	skills, err := c.sessionSkills(actor, session)
	if err != nil {
		return nil, err
	}
	return &skills, nil
}
