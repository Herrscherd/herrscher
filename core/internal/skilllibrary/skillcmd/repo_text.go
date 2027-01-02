package skillcmd

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillrepo"
	"github.com/Herrscherd/herrscher/core/skills"
)

type repoRefusalView struct {
	Name   string `json:"name"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason"`
}

type repoView struct {
	ID         int               `json:"id"`
	Origin     string            `json:"origin"`
	Ref        string            `json:"ref,omitempty"`
	Path       string            `json:"path,omitempty"`
	Owner      string            `json:"owner"`
	Checked    string            `json:"checked,omitempty"`
	Commit     string            `json:"commit,omitempty"`
	Error      string            `json:"error,omitempty"`
	ErrorText  string            `json:"error_text,omitempty"`
	Created    []string          `json:"created,omitempty"`
	Adopted    []string          `json:"adopted,omitempty"`
	Announced  []string          `json:"announced,omitempty"`
	Proposed   []string          `json:"proposed,omitempty"`
	Unchanged  []string          `json:"unchanged,omitempty"`
	Collisions []string          `json:"collisions,omitempty"`
	Refused    []repoRefusalView `json:"refused,omitempty"`
	Warned     []repoRefusalView `json:"warned,omitempty"`
	Missing    []string          `json:"missing,omitempty"`
}

func (c commands) textIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return c.Messages.For(lang).Text(key, params)
}

func (c commands) printedIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return c.textIn(lang, key, clitext.Printable(params))
}

func skillRepoFaultKey(fault skillrepo.Fault) clitext.Key {
	switch fault {
	case skillrepo.FaultOrigin:
		return clitext.HostFaultSkillRepoOrigin
	case skillrepo.FaultRef:
		return clitext.HostFaultSkillRepoRef
	case skillrepo.FaultPath:
		return clitext.HostFaultSkillRepoPath
	case skillrepo.FaultRelative:
		return clitext.HostFaultSkillRepoRelative
	case skillrepo.FaultLarge:
		return clitext.HostFaultSkillRepoLarge
	case skillrepo.FaultCheckout:
		return clitext.HostFaultSkillRepoCheckout
	case skillrepo.FaultDuplicate:
		return clitext.HostFaultSkillRepoDuplicate
	case skillrepo.FaultLimit:
		return clitext.HostFaultSkillRepoLimit
	case skillrepo.FaultUnknown:
		return clitext.HostFaultSkillRepoUnknown
	case skillrepo.FaultBusy:
		return clitext.HostFaultSkillRepoBusy
	case skillrepo.FaultSkipped:
		return clitext.HostFaultSkillRepoSkipped
	case skillrepo.FaultStorage:
		return clitext.HostFaultSkillStorage
	}
	return clitext.HostFaultSkillStorage
}

func repoFaultParams(key clitext.Key, followID int) clitext.Params {
	if key == clitext.HostFaultSkillRepoUnknown {
		return clitext.Params{clitext.ParamID: followID}
	}
	return nil
}

func (c commands) repoWithReport(lang i18n.Language, view repoView, report skillrepo.Report) repoView {
	view.Commit = report.Commit
	view.Created = report.Created
	view.Adopted = report.Adopted
	view.Announced = report.Announced
	view.Proposed = report.Proposed
	view.Unchanged = report.Unchanged
	view.Collisions = report.Collisions
	view.Missing = report.Missing
	for index := range report.Refused {
		view.Refused = append(view.Refused, c.refusalOf(lang, report.Refused[index]))
	}
	for index := range report.Warnings {
		view.Warned = append(view.Warned, repoRefusalView{Name: report.Warnings[index].Name, Reason: warningLocations(report.Warnings[index].Findings)})
	}
	return view
}

func warningLocations(findings []skills.Finding) string {
	locations := make([]string, 0, len(findings))
	for index := range findings {
		locations = append(locations, findings[index].File+":"+strconv.Itoa(findings[index].Line))
	}
	return strings.Join(locations, ", ")
}

func (c commands) refusalOf(lang i18n.Language, refusal skillrepo.Refusal) repoRefusalView {
	key, params := refusalKey(refusal.Name, refusal.Err)
	return repoRefusalView{Name: refusal.Name, Code: string(key), Reason: c.textIn(lang, key, params)}
}

func refusalKey(name string, err error) (clitext.Key, clitext.Params) {
	for _, known := range skillFaults() {
		if errors.Is(err, known.cause) {
			if known.named {
				return known.key, clitext.Params{clitext.ParamName: name}
			}
			return known.key, nil
		}
	}
	switch {
	case errors.Is(err, skillrepo.ErrLinkedSkill):
		return clitext.HostFaultSkillRefused, clitext.Params{clitext.ParamName: name}
	case errors.Is(err, skilllibrary.ErrTooManyProposals):
		return clitext.HostFaultSkillProposalLimit, nil
	}
	slog.Error("a skill of a followed repository was refused", "skill", name, "cause", err)
	return clitext.HostFaultSkillStorage, nil
}

func (c commands) repoViewOf(actor authz.Actor, follow skilllibrary.Follow) repoView {
	view := repoView{
		ID:      follow.ID,
		Origin:  follow.Origin,
		Ref:     follow.Ref,
		Path:    follow.Path,
		Owner:   c.ownerLabel(actor, follow.Owner),
		Checked: repoInstant(follow.Checked),
		Commit:  follow.Commit,
		Error:   follow.Error,
	}
	if view.Error != "" {
		view.ErrorText = c.faultText(c.Language(), view.Error, view.ID)
	}
	return view
}

func repoInstant(instant time.Time) string {
	if instant.IsZero() {
		return ""
	}
	return instant.Format(time.RFC3339)
}

func (c commands) repoReportText(lang i18n.Language, header string, view repoView) string {
	lines := []string{header}
	parts := []struct {
		key   clitext.Key
		names []string
	}{
		{clitext.HostSkillRepoCreated, view.Created},
		{clitext.HostSkillRepoAdopted, view.Adopted},
		{clitext.HostSkillRepoAnnounced, view.Announced},
		{clitext.HostSkillRepoProposed, view.Proposed},
		{clitext.HostSkillRepoUnchanged, view.Unchanged},
		{clitext.HostSkillRepoCollision, view.Collisions},
		{clitext.HostSkillRepoMissing, view.Missing},
	}
	for index := range parts {
		if len(parts[index].names) > 0 {
			lines = append(lines, c.printedIn(lang, parts[index].key, clitext.Params{clitext.ParamNames: strings.Join(parts[index].names, ", ")}))
		}
	}
	for index := range view.Refused {
		lines = append(lines, c.printedIn(lang, clitext.HostSkillRepoRefused, clitext.Params{
			clitext.ParamName:   view.Refused[index].Name,
			clitext.ParamReason: view.Refused[index].Reason,
		}))
	}
	for index := range view.Warned {
		lines = append(lines, c.printedIn(lang, clitext.HostSkillRepoWarned, clitext.Params{
			clitext.ParamName:   view.Warned[index].Name,
			clitext.ParamReason: view.Warned[index].Reason,
		}))
	}
	return strings.Join(lines, "\n")
}

func (c commands) repoListText(lang i18n.Language, views []repoView) string {
	if len(views) == 0 {
		return c.textIn(lang, clitext.HostSkillRepoNone, nil)
	}
	lines := make([]string, 0, len(views))
	for index := range views {
		lines = append(lines, c.repoLineText(lang, views[index]))
	}
	return strings.Join(lines, "\n")
}

func (c commands) repoLineText(lang i18n.Language, view repoView) string {
	row := c.repoRowText(lang, view)
	if view.Error == "" {
		return row
	}
	return c.printedIn(lang, clitext.HostSkillRepoFailed, clitext.Params{
		clitext.ParamRow:   row,
		clitext.ParamError: c.faultText(lang, view.Error, view.ID),
	})
}

func (c commands) repoRowText(lang i18n.Language, view repoView) string {
	ref := view.Ref
	if ref == "" {
		ref = c.textIn(lang, clitext.HostSkillRepoDefaultRef, nil)
	}
	path := view.Path
	if path == "" {
		path = c.textIn(lang, clitext.HostSkillRepoWholeRepo, nil)
	}
	when := view.Checked
	if when == "" {
		when = c.textIn(lang, clitext.HostSkillRepoNever, nil)
	}
	commit := view.Commit
	if commit == "" {
		commit = c.textIn(lang, clitext.HostSkillRepoNotRead, nil)
	}
	return c.printedIn(lang, clitext.HostSkillRepoRow, clitext.Params{
		clitext.ParamID:     view.ID,
		clitext.ParamOrigin: view.Origin,
		clitext.ParamRef:    ref,
		clitext.ParamPath:   path,
		clitext.ParamOwner:  view.Owner,
		clitext.ParamWhen:   when,
		clitext.ParamCommit: commit,
	})
}

func (c commands) faultText(lang i18n.Language, fault string, followID int) string {
	key := skillRepoFaultKey(skillrepo.Fault(fault))
	return c.textIn(lang, key, repoFaultParams(key, followID))
}
