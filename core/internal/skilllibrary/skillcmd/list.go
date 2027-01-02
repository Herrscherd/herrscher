package skillcmd

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	provenanceRepo   = "repo"
	provenanceMemory = "memory"
	originLearned    = "learned"
	originInstalled  = "installed"
	originConfig     = "config"
	originLibrary    = "library"
	originRoot       = "root"
	scopeAgent       = "agent"
	scopeProject     = "project"
	scopeUser        = "user"
	scopeOrg         = "org"
	sharingApproved  = "approved"
	sharingPrivate   = "private"
	neverSeen        = "never"
	originKept       = "kept"
)

type row struct {
	reasonFields

	Name        string          `json:"name,omitempty"`
	Label       string          `json:"label"`
	Origin      string          `json:"origin"`
	State       string          `json:"state,omitempty"`
	Unreadable  bool            `json:"unreadable,omitempty"`
	Approved    bool            `json:"approved"`
	Sharing     string          `json:"sharing,omitempty"`
	Scope       string          `json:"scope"`
	Agents      []string        `json:"agents,omitempty"`
	LastSeen    string          `json:"lastSeen,omitempty"`
	Description string          `json:"description,omitempty"`
	Version     string          `json:"version,omitempty"`
	MenuTokens  int             `json:"menuTokens"`
	Path        string          `json:"path,omitempty"`
	Offered     bool            `json:"offered"`
	Owner       string          `json:"owner,omitempty"`
	Source      string          `json:"source,omitempty"`
	Uses        []setView       `json:"uses,omitempty"`
	Copies      []copyView      `json:"copies,omitempty"`
	Edits       []editView      `json:"edits,omitempty"`
	Fault       string          `json:"fault,omitempty"`
	Sessions    *int            `json:"sessions,omitempty"`
	EverShared  bool            `json:"everShared,omitempty"`
	Provenance  *provenanceView `json:"provenance,omitempty"`
}

type provenanceView struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Ref  string `json:"ref,omitempty"`
}

func (c commands) list(ctx context.Context, input command.Input) (contracts.Result, error) {
	return c.Lend(ctx, func(held memory.Memory) (contracts.Result, error) {
		settings := c.Settings()
		actor := c.reader(ctx)
		session, err := c.sessionFrom(actor, input)
		if err != nil {
			return contracts.Result{}, err
		}
		learned, err := held.Search(ctx, memory.Query{Kinds: []memory.NodeKind{memory.KindSkill}, IncludeArchived: true})
		if err != nil {
			return contracts.Result{}, err
		}
		library, err := c.Desk.List(actor)
		if err != nil {
			return contracts.Result{}, c.storageFault("", err)
		}
		follows, err := c.Desk.Follows(actor)
		if err != nil {
			return contracts.Result{}, c.storageFault("", err)
		}
		copies, err := c.Desk.CopiesIn(actor, c.knownRoots)
		if err != nil {
			return contracts.Result{}, c.storageFault("", err)
		}
		limit := cli.Limit(input, paramLimit, cli.ListLimit)
		kept := c.libraryRows(actor, library, repoProvenance(follows))
		c.placeRows(kept, library.Uses, copies, session, c.hostName())
		kept = append(kept, rootRows(copies.Roots)...)
		kept = append(kept, keptRows(session.Edits)...)
		if session.Fault != nil {
			kept = append(kept, rootRows([]skilllibrary.RootFault{*session.Fault})...)
		}
		damaged := damagedRows(library.Damaged, session)
		rows := append(sessionRows(learned, settings, limit, c.sessionCounts(learned)), kept...)
		rows = append(rows, damaged...)
		lang := c.Language()
		return cli.Rendered(cli.Rows(rows), func(*clitext.Messages, i18n.Language) (string, error) {
			return c.listText(lang, learned[:min(limit, len(learned))], kept, damaged), nil
		}), nil
	})
}

func (c commands) sessionCounts(learned []memory.Node) map[string]int {
	if len(learned) == 0 || c.Openings == nil {
		return nil
	}
	now := c.now()
	found, unreadable, err := c.Openings(now.Add(-skillopening.Retention), now)
	if err != nil || len(unreadable) > 0 {
		return nil
	}
	sessionsOf := make(map[string]map[string]bool)
	for _, opening := range found {
		if sessionsOf[opening.Skill] == nil {
			sessionsOf[opening.Skill] = make(map[string]bool)
		}
		sessionsOf[opening.Skill][opening.Session] = true
	}
	counts := make(map[string]int, len(sessionsOf))
	for name, sessions := range sessionsOf {
		counts[name] = len(sessions)
	}
	return counts
}

func sessionRows(learned []memory.Node, settings Settings, limit int, counts map[string]int) []row {
	rows := make([]row, 0, len(learned))
	candidates := make([]skills.Candidate, 0, len(learned))
	for _, node := range learned {
		found := learnedRow(node)
		if counts != nil {
			sessions := counts[node.Key]
			found.Sessions = &sessions
		}
		rows = append(rows, found)
		candidates = append(candidates, skills.Candidate{Key: found.Name, Name: found.Label, Origin: skills.OriginLearned, Projected: skills.IsProjected(node)})
	}
	for _, installed := range skills.Installed() {
		rows = append(rows, folderRow(installed, installed.Name, originInstalled))
		candidates = append(candidates, skills.Candidate{Key: installed.Name, Name: installed.Name, Origin: skills.OriginInstalled})
	}
	for _, configured := range skills.Discover(settings.Roots) {
		rows = append(rows, folderRow(configured, configured.Dir, originConfig))
		candidates = append(candidates, skills.Candidate{Key: configured.Dir, Name: configured.Name, Origin: skills.OriginConfigured})
	}
	if settings.Offered {
		for index, offered := range skills.Offered(candidates) {
			rows[index].Offered = offered
		}
	}
	if len(learned) <= limit {
		return rows
	}
	return append(rows[:limit:limit], rows[len(learned):]...)
}

func learnedRow(node memory.Node) row {
	label := skills.LearnedName(node.Key)
	description := skills.NormalizeDescription(node.Title)
	found := row{
		Name:        node.Key,
		Label:       label,
		Origin:      originLearned,
		Provenance:  memoryProvenance(node.Key),
		State:       skills.StateOf(node),
		Approved:    isApproved(node),
		Sharing:     sharingOf(node),
		Scope:       scopeProject,
		LastSeen:    node.Meta[memory.MetaLastSeen],
		Description: description,
		MenuTokens:  skills.MenuTokens(label, description),
	}
	if !found.Approved {
		found.Scope, found.Agents = scopeAgent, learnerOf(node.Key)
	}
	return found
}

func memoryProvenance(key string) *provenanceView {
	parts := strings.Split(key, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] != "skills" {
		return nil
	}
	return &provenanceView{Kind: provenanceMemory, Name: parts[0]}
}

func repoProvenance(follows []skilllibrary.Follow) map[string]*provenanceView {
	ordered := slices.Clone(follows)
	slices.SortFunc(ordered, func(a, b skilllibrary.Follow) int { return cmp.Compare(a.ID, b.ID) })
	found := make(map[string]*provenanceView)
	for index := range ordered {
		for _, skill := range ordered[index].Skills {
			if _, seen := found[skill.Name]; !seen {
				found[skill.Name] = &provenanceView{Kind: provenanceRepo, Name: withoutCredentials(ordered[index].Origin), Ref: ordered[index].Ref}
			}
		}
	}
	return found
}

func withoutCredentials(origin string) string {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User == nil {
		return origin
	}
	parsed.User = nil
	return parsed.String()
}

func (c commands) hostName() string {
	name, err := c.Hostname()
	if err != nil {
		return ""
	}
	return name
}

func learnerOf(key string) []string {
	parts := strings.Split(key, "/")
	if len(parts) != 4 || parts[0] != "agents" || parts[2] != "skills" || parts[1] == "" {
		return nil
	}
	return []string{parts[1]}
}

func folderRow(found skills.Skill, name, origin string) row {
	return row{
		Name:        name,
		Label:       found.Name,
		Origin:      origin,
		Scope:       scopeUser,
		Description: found.Description,
		Version:     found.Version,
		MenuTokens:  skills.MenuTokens(found.Name, found.Description),
		Path:        found.Dir,
	}
}

func (c commands) libraryRows(actor authz.Actor, library skilllibrary.Listing, origins map[string]*provenanceView) []row {
	rows := make([]row, 0, len(library.Skills))
	for _, listed := range library.Skills {
		skill := listed.Skill
		found := row{
			Name:       skill.Name(),
			Label:      skill.Name(),
			Origin:     originLibrary,
			Scope:      scopeOf(skill.Owner()),
			Version:    strconv.Itoa(skill.Current().Number),
			Owner:      c.ownerLabel(actor, skill.Owner()),
			Source:     sourceLabel(skill.Source()),
			Unreadable: listed.Unreadable,
			EverShared: skill.EverShared(),
			Provenance: origins[skill.Name()],
		}
		if !listed.Unreadable {
			found.Description = listed.Description
			found.MenuTokens = skills.MenuTokens(skill.Name(), listed.Description)
		}
		rows = append(rows, found)
	}
	return rows
}

func (c commands) placeRows(rows []row, uses map[string][]skilllibrary.SkillUse, copies skilllibrary.Copies, session skilllibrary.SessionSkills, host string) {
	reasons := reasonsByName(session.Standings)
	for index := range rows {
		name := rows[index].Name
		rows[index].Uses = setViews(uses[name])
		rows[index].Copies = copyViews(copies.Found, name, host)
		rows[index].reasonFields = reasons[name]
		rows[index].Edits = editViews(session.Edits, name)
	}
}

func damagedRows(names []string, session skilllibrary.SessionSkills) []row {
	reasons := reasonsByName(session.Standings)
	rows := make([]row, 0, len(names))
	for _, name := range names {
		rows = append(rows, row{Name: name, Label: name, Origin: originLibrary, Unreadable: true, reasonFields: reasons[name]})
	}
	return rows
}

func rootRows(faults []skilllibrary.RootFault) []row {
	rows := make([]row, 0, len(faults))
	for _, fault := range faults {
		rows = append(rows, row{Origin: originRoot, Unreadable: true, Path: fault.Root, Fault: fault.Err.Error()})
	}
	return rows
}

func keptRows(edits []skilllibrary.ProjectionEdit) []row {
	views := keptViews(edits)
	rows := make([]row, 0, len(views))
	for _, view := range views {
		rows = append(rows, row{Name: view.Name, Label: view.Name, Origin: originKept, Path: view.Path})
	}
	return rows
}

func scopeOf(owner skilllibrary.Owner) string {
	switch owner.Kind() {
	case skilllibrary.OwnerPerson:
		return scopeUser
	case skilllibrary.OwnerOrg:
		return scopeOrg
	case skilllibrary.OwnerProject:
		return scopeProject
	}
	return scopeProject
}

func (c commands) listText(lang i18n.Language, learned []memory.Node, library, damaged []row) string {
	texts := c.Messages.For(lang)
	var lines []string
	for _, node := range learned {
		lastUsed := texts.Text(clitext.HostMemorySkillLastUsed, clitext.Params{clitext.ParamWhen: lastSeenOf(node)})
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s\t%s", node.Key, skills.StateOf(node), sharingOf(node), lastUsed))
	}
	if len(learned) == 0 && len(library) == 0 {
		lines = append(lines, texts.Text(clitext.HostMemorySkillsNone, nil))
	}
	for index := range library {
		lines = append(lines, c.rowLines(lang, &library[index])...)
	}
	for index := range damaged {
		lines = append(lines, texts.Text(clitext.HostSkillLibUnreadable, clitext.Params{clitext.ParamName: damaged[index].Name}))
		lines = append(lines, c.reasonLines(lang, damaged[index].reasonFields)...)
	}
	return strings.Join(lines, "\n")
}

func (c commands) rowLines(lang i18n.Language, found *row) []string {
	switch found.Origin {
	case originRoot:
		return []string{c.escapedText(lang, clitext.HostSkillLibRootUnreadable, clitext.Params{clitext.ParamRoot: found.Path, clitext.ParamReason: found.Fault})}
	case originKept:
		return []string{c.keptText(lang, found.Path)}
	}
	key := clitext.Key(clitext.HostSkillLibListRow)
	if found.Unreadable {
		key = clitext.HostSkillLibContentUnreadable
	}
	lines := []string{c.Messages.For(lang).Text(key, clitext.Params{clitext.ParamName: found.Name, clitext.ParamOwner: found.Owner, clitext.ParamSource: found.Source, clitext.ParamVersion: found.Version})}
	for _, use := range found.Uses {
		lines = append(lines, "\t"+c.useText(lang, use))
	}
	for _, copied := range found.Copies {
		lines = append(lines, "\t"+c.copyText(lang, copied))
	}
	lines = append(lines, c.reasonLines(lang, found.reasonFields)...)
	for _, edit := range found.Edits {
		lines = append(lines, "\t"+c.editText(lang, edit))
	}
	return lines
}

func (c commands) reasonLines(lang i18n.Language, fields reasonFields) []string {
	if fields.reason == 0 {
		return nil
	}
	return []string{"\t" + c.reasonText(lang, fields)}
}

func isApproved(node memory.Node) bool {
	return node.Meta[memory.MetaApproved] != ""
}

func sharingOf(node memory.Node) string {
	if isApproved(node) {
		return sharingApproved
	}
	return sharingPrivate
}

func lastSeenOf(node memory.Node) string {
	if lastSeen := node.Meta[memory.MetaLastSeen]; lastSeen != "" {
		return lastSeen
	}
	return neverSeen
}
