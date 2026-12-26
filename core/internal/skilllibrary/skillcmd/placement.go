package skillcmd

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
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
